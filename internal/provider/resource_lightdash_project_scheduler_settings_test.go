// Copyright 2023 Ubie, inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      https://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
)

func TestProjectSchedulerSettingsImportID(t *testing.T) {
	const org = "11111111-1111-4111-8111-111111111111"
	const project = "22222222-2222-4222-8222-222222222222"
	const timezone = "Asia/Tokyo"
	const canonicalID = "organizations/" + org + "/projects/" + project + "/scheduler_settings"
	const legacyID = "organizations/" + org + "/scheduler_settings/" + project

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/"+project:
			_, _ = w.Write([]byte(`{"status":"ok","results":{"projectUuid":"` + project + `","schedulerTimezone":"` + timezone + `"}}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/projects/"+project+"/schedulerSettings":
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	ctx := context.Background()
	r := &projectSchedulerSettingsResource{client: &api.Client{HostUrl: server.URL, HTTPClient: server.Client()}}
	schemaResp := resource.SchemaResponse{}
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("load schema: %v", schemaResp.Diagnostics)
	}

	want := projectSchedulerSettingsResourceModel{
		ID:                types.StringValue(canonicalID),
		OrganizationUUID:  types.StringValue(org),
		ProjectUUID:       types.StringValue(project),
		SchedulerTimezone: types.StringValue(timezone),
	}

	importState := func(t *testing.T, id string) {
		t.Helper()
		resp := resource.ImportStateResponse{State: tfsdk.State{
			Schema: schemaResp.Schema,
			Raw:    tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil),
		}}
		r.ImportState(ctx, resource.ImportStateRequest{ID: id}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("import %q: %v", id, resp.Diagnostics)
		}

		var got projectSchedulerSettingsResourceModel
		if diags := resp.State.Get(ctx, &got); diags.HasError() {
			t.Fatalf("decode imported state: %v", diags)
		}
		if got != want {
			t.Fatalf("import %q populated state %+v, want %+v", id, got, want)
		}
	}

	t.Run("documented ID", func(t *testing.T) { importState(t, canonicalID) })
	t.Run("legacy ID", func(t *testing.T) { importState(t, legacyID) })
	t.Run("create and reimport", func(t *testing.T) {
		values := tfsdk.State{Schema: schemaResp.Schema}
		plan := want
		plan.ID = types.StringUnknown()
		if diags := values.Set(ctx, plan); diags.HasError() {
			t.Fatalf("encode plan: %v", diags)
		}

		resp := resource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
		r.Create(ctx, resource.CreateRequest{
			Plan: tfsdk.Plan{Schema: schemaResp.Schema, Raw: values.Raw},
		}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("create: %v", resp.Diagnostics)
		}
		var created projectSchedulerSettingsResourceModel
		if diags := resp.State.Get(ctx, &created); diags.HasError() {
			t.Fatalf("decode created state: %v", diags)
		}
		importState(t, created.ID.ValueString())
		if created != want {
			t.Fatalf("create populated state %+v, want %+v", created, want)
		}
	})
}
