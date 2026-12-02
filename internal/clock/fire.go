package clock

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/realnighthawk/life-engine/internal/engine"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

// The Schedule sets this on every workflow it starts: the instant the firing was scheduled for, which is what names the
// occurrence (a catch-up firing starts later than it was due).
var saScheduledStart = temporal.NewSearchAttributeKeyTime("TemporalScheduledStartTime")

// FireScheduled is what the Fire activity is given.
type FireScheduled struct {
	ItemID    string    `json:"item_id"`
	Scheduled time.Time `json:"scheduled"`
}

// FireWorkflow is one alert coming due. It asks the engine what to deliver, then posts the notice to the gateway, which stores
// it and pushes it to the person's devices. Each step is an activity with its own retries, so a delivery that fails is retried,
// and one that cannot be made fails the workflow where it can be seen. mcp-hub is not involved: it carries events from
// external connections to the agent, not the engine's own alerts.
func FireWorkflow(ctx workflow.Context, in FireInput) error {
	scheduled, ok := workflow.GetTypedSearchAttributes(ctx).GetTime(saScheduledStart)
	if !ok {
		scheduled = workflow.GetInfo(ctx).WorkflowStartTime // started by hand, not by a Schedule
	}
	opts := workflow.ActivityOptions{StartToCloseTimeout: 30 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{InitialInterval: 2 * time.Second, BackoffCoefficient: 2, MaximumInterval: time.Minute, MaximumAttempts: 6}}
	ctx = workflow.WithActivityOptions(ctx, opts)
	var res engine.FireResult
	if err := workflow.ExecuteActivity(ctx, "Fire", FireScheduled{ItemID: in.ItemID, Scheduled: scheduled}).Get(ctx, &res); err != nil {
		return err
	}
	if res.Notify != nil {
		return workflow.ExecuteActivity(ctx, "Notify", *res.Notify).Get(ctx, nil)
	}
	workflow.GetLogger(ctx).Info("alert handled", "item", in.ItemID, "fired", res.Fired, "skip", res.Skip)
	return nil
}

// Activities carry out a firing.
type Activities struct {
	Service *engine.Service
	Client  client.Client
	Cfg     Config
}

func (a *Activities) Fire(ctx context.Context, in FireScheduled) (engine.FireResult, error) {
	return a.Service.Fire(ctx, in.ItemID, in.Scheduled)
}

// Notify posts a person's alert to the gateway's events intake. The gateway deduplicates by event_id, so a retry after a lost
// response stores one notice. Anything but a 2xx is an error, and the activity is retried.
func (a *Activities) Notify(ctx context.Context, n engine.FireNotice) error {
	if a.Cfg.GatewayEventsURL == "" {
		return temporal.NewNonRetryableApplicationError("GATEWAY_EVENTS_URL is not configured: nowhere to send a person's alert", "NotConfigured", nil)
	}
	body, err := json.Marshal(map[string]any{
		"tenant_slug": a.Cfg.TenantSlug, "source": "life", "event_key": "life:alert", "event_id": n.EventID, "detail": n.Detail,
		"notice": map[string]any{"kind": "alert", "title": n.Title, "body": n.Body, "priority": n.Priority,
			"link": map[string]string{"entity": n.LinkEntity, "id": n.LinkID}},
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.Cfg.GatewayEventsURL, bytes.NewReader(body))
	if err != nil {
		return temporal.NewNonRetryableApplicationError(err.Error(), "BadRequest", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if a.Cfg.GatewayEventsToken != "" {
		req.Header.Set("Authorization", "Bearer "+a.Cfg.GatewayEventsToken)
	}
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		// A request the gateway can never accept (bad event, wrong tenant) is not retried; a wrong token or a server error may be.
		if resp.StatusCode == http.StatusBadRequest {
			return temporal.NewNonRetryableApplicationError(fmt.Sprintf("the gateway refused the alert: %d %s", resp.StatusCode, msg), "Refused", nil)
		}
		return fmt.Errorf("the gateway answered %d: %s", resp.StatusCode, msg)
	}
	return nil
}

// Run starts the worker for the engine's task queue and returns when ctx ends.
func (k *Clock) Run(ctx context.Context, svc *engine.Service) error {
	w := worker.New(k.c, k.cfg.TaskQueue, worker.Options{})
	w.RegisterWorkflowWithOptions(FireWorkflow, workflow.RegisterOptions{Name: "FireWorkflow"})
	acts := &Activities{Service: svc, Client: k.c, Cfg: k.cfg}
	w.RegisterActivity(acts)
	if err := w.Start(); err != nil {
		return err
	}
	<-ctx.Done()
	w.Stop()
	return nil
}
