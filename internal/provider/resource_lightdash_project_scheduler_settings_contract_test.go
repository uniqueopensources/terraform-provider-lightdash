package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
)

type schedulerFixtureTransport func(*http.Request) (*http.Response, error)

func (f schedulerFixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestContractProjectSchedulerSettingsImport(t *testing.T) {
	ctx := context.Background()
	const org = "11111111-1111-4111-8111-111111111111"
	const project = "22222222-2222-4222-8222-222222222222"
	const canonical = "organizations/" + org + "/projects/" + project + "/scheduler_settings"
	const legacy = "organizations/" + org + "/scheduler_settings/" + project
	const tz = "Asia/Tokyo"
	var methods []string
	r := &projectSchedulerSettingsResource{client: &api.Client{
		HostUrl: "http://fixture.invalid",
		HTTPClient: &http.Client{Transport: schedulerFixtureTransport(func(req *http.Request) (*http.Response, error) {
			methods = append(methods, req.Method)
			if req.URL.Host != "fixture.invalid" {
				return nil, fmt.Errorf("unexpected synthetic request host %q", req.URL.Host)
			}
			projectPath := "/api/v1/projects/" + project
			var body string
			switch {
			case req.Method == http.MethodPatch && req.URL.Path == projectPath+"/schedulerSettings":
				var values map[string]string
				if err := json.NewDecoder(req.Body).Decode(&values); err != nil {
					return nil, err
				}
				if values["schedulerTimezone"] != tz {
					return nil, fmt.Errorf("wrong fixture update: %v", values)
				}
				body = `{"status":"ok","results":{}}`
			case req.Method == http.MethodGet && req.URL.Path == projectPath:
				body = fmt.Sprintf(`{"status":"ok","results":{"projectUuid":"%s","organizationUuid":"%s","schedulerTimezone":"%s"}}`, project, org, tz)
			default:
				return nil, fmt.Errorf("unexpected synthetic request %s %s", req.Method, req.URL.Path)
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
		})},
	}}
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("read actual schema: %v", schemaResp.Diagnostics)
	}
	newState := func(model projectSchedulerSettingsResourceModel) tfsdk.State {
		s := tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil)}
		if diags := s.Set(ctx, &model); diags.HasError() {
			t.Fatalf("set fixture state: %v", diags)
		}
		return s
	}
	id := func(s tfsdk.State) string {
		var value types.String
		if diags := s.GetAttribute(ctx, path.Root("id"), &value); diags.HasError() {
			t.Fatalf("read actual state.id: %v", diags)
		}
		return value.ValueString()
	}
	plan := newState(projectSchedulerSettingsResourceModel{
		OrganizationUUID: types.StringValue(org), ProjectUUID: types.StringValue(project), SchedulerTimezone: types.StringValue(tz),
	})
	cr := resource.CreateResponse{State: newState(projectSchedulerSettingsResourceModel{})}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: schemaResp.Schema, Raw: plan.Raw}}, &cr)
	if cr.Diagnostics.HasError() {
		t.Fatalf("actual Create: %v", cr.Diagnostics)
	}
	createdID := id(cr.State)
	t.Logf("actual Create id: %s", createdID)
	if createdID != canonical {
		t.Errorf("created id = %q; want documented %q", createdID, canonical)
	}
	for _, tc := range []struct{ name, input string }{{"state ID from Create", createdID}, {"documented ID", canonical}, {"legacy ID already found in state", legacy}} {
		t.Run(tc.name, func(t *testing.T) {
			resp := resource.ImportStateResponse{State: newState(projectSchedulerSettingsResourceModel{})}
			r.ImportState(ctx, resource.ImportStateRequest{ID: tc.input}, &resp)
			if resp.Diagnostics.HasError() {
				t.Errorf("actual ImportState(%q): %v", tc.input, resp.Diagnostics)
				return
			}
			t.Logf("actual ImportState(%q) id = %q", tc.input, id(resp.State))
			if got := id(resp.State); got != canonical {
				t.Errorf("imported id = %q; want %q", got, canonical)
			}
		})
	}
	t.Logf("all HTTP handled in memory: %v", methods)
}
