// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package memory

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"code.byted.org/lark_search/larksuite-cli/errs"
	"code.byted.org/lark_search/larksuite-cli/internal/cmdutil"
	"code.byted.org/lark_search/larksuite-cli/internal/httpmock"
	"code.byted.org/lark_search/larksuite-cli/internal/output"
)

func TestWorkMapGetRoot(t *testing.T) {
	t.Setenv(envMemoryTTEnv, "")
	f, stdout, stderr, reg := cmdutil.TestFactory(t, memoryTestConfig(t))
	stub := &httpmock.Stub{Method: http.MethodPost, URL: getMemoryAPIPath, RawBody: []byte(`{
		"code":0,"data":{"data":{"memory_key":"work_context_map","status":"ready",
		"payload":"{\"files\":[{\"markdown\":\"Mirror\"}],\"latest\":{\"files\":[{\"markdown\":\"# 工作地图\\n项目 [P1]\"},{\"markdown\":\"## 引用\\nP1=proj_reading\"}]}}"}}}`)}
	reg.Register(stub)
	err := runMemoryShortcut(t, MemoryGet, []string{"+get", "--memory-key", "work_map", "--as", "user"}, f, stdout)
	require.NoError(t, err)
	require.JSONEq(t, `{"memory_key":"work_context_map","payload_mode":"node"}`, string(stub.CapturedBody))
	require.JSONEq(t, `{"ok":true,"identity":"user","data":{"memory_key":"work_map","payload":"# 工作地图\n项目 [P1]\n\n## 引用\nP1=proj_reading"}}`, stdout.String())
	require.Empty(t, stderr.String())
	assertMemoryLaneHeader(t, stub.CapturedHeaders, "ppe_memory_build_283")
}

func TestWorkMapGetBatch(t *testing.T) {
	const success = `{"sub_key":"project/读取","ok":true,"payload":"## Read"}`
	const missing = `{"sub_key":"project/missing","ok":false,"error":{"code":"NODE_NOT_FOUND","message":"Subgraph was not found"}}`
	const missingOutput = `{"sub_key":"project/missing","ok":false,"error":{"type":"api","subtype":"not_found","message":"Subgraph was not found"}}`
	const empty = `{"sub_key":"project/读取","ok":true,"payload":" "}`
	const emptyOutput = `{"sub_key":"project/读取","ok":false,"error":{"type":"internal","subtype":"invalid_response","message":"Subgraph response is missing a result or non-empty Markdown","log_id":"log-work-map-batch"}}`
	for _, tc := range []struct {
		name       string
		keys       []string
		items      string
		wantItems  string
		httpStatus int
		apiCode    int
		partial    bool
	}{
		{"single", []string{"project/读取"}, success, success, 200, 0, false},
		{"mixed", []string{"project/读取", "project/missing"}, success + "," + missing, success + "," + missingOutput, 200, 0, true},
		{"duplicate missing key", []string{"project/missing", "project/missing"}, missing + "," + missing, missingOutput + "," + missingOutput, 200, 0, true},
		{"empty Markdown item", []string{"project/读取"}, empty, emptyOutput, 200, 0, true},
		{"not-found HTTP response with items", []string{"project/missing"}, missing, missingOutput, 404, 404, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(envMemoryTTEnv, "")
			f, stdout, stderr, reg := cmdutil.TestFactory(t, memoryTestConfig(t))
			stub := &httpmock.Stub{
				Method: http.MethodPost, URL: getMemoryAPIPath, Status: tc.httpStatus,
				Headers: http.Header{"Content-Type": {"application/json"}, "X-Tt-Logid": {"log-work-map-batch"}},
				RawBody: []byte(fmt.Sprintf(`{"code":%d,"msg":"work map result","data":{"memory_key":"work_context_map","items":[%s]}}`, tc.apiCode, tc.items)),
			}
			reg.Register(stub)
			args := []string{"+get", "--memory-key", "work_map", "--as", "user"}
			for _, key := range tc.keys {
				args = append(args, "--sub-key", key)
			}
			err := runMemoryShortcut(t, MemoryGet, args, f, stdout)
			if tc.partial {
				var partial *output.PartialFailureError
				require.ErrorAs(t, err, &partial)
				require.Equal(t, output.ExitAPI, output.ExitCodeOf(err))
			} else {
				require.NoError(t, err)
			}
			require.Empty(t, stderr.String())
			require.JSONEq(t, fmt.Sprintf(`{"ok":%t,"identity":"user","data":{"memory_key":"work_map","items":[%s]}}`, !tc.partial, tc.wantItems), stdout.String())
			var request struct {
				MemoryKey   string          `json:"memory_key"`
				PayloadMode string          `json:"payload_mode"`
				VariantKey  json.RawMessage `json:"variant_key"`
				SubKeys     []string        `json:"sub_keys"`
			}
			require.NoError(t, json.Unmarshal(stub.CapturedBody, &request))
			require.Equal(t, "work_context_map", request.MemoryKey)
			require.Equal(t, "node", request.PayloadMode)
			require.Empty(t, request.VariantKey)
			require.Equal(t, tc.keys, request.SubKeys)
			assertMemoryLaneHeader(t, stub.CapturedHeaders, "ppe_memory_build_283")
		})
	}
}

func TestWorkMapHeadersRespectExplicitLane(t *testing.T) {
	t.Setenv(envMemoryTTEnv, " other_memory_lane ")
	assertMemoryLaneHeader(t, workMapHeaders(), "other_memory_lane")
}

func TestWorkMapGetRequestErrors(t *testing.T) {
	for _, tc := range []struct {
		name      string
		response  string
		status    int
		category  errs.Category
		subtype   errs.Subtype
		code      int
		retryable bool
		retry     int
	}{
		{"not initialized", `{"code":404,"msg":"not found","data":{"error":{"code":"MAP_NOT_INITIALIZED","message":"no map"}}}`, 404, errs.CategoryAPI, errs.SubtypeNotFound, 404, false, 0},
		{"generating", `{"code":0,"data":{"status":"generating"}}`, 200, errs.CategoryAPI, errs.SubtypeConflict, 0, true, 3},
		{"missing scope", `{"code":99991679,"msg":"missing scope"}`, 403, errs.CategoryAuthorization, errs.SubtypeMissingScope, 99991679, false, 0},
		{"resource denied", `{"code":403,"msg":"access denied"}`, 403, errs.CategoryAuthorization, errs.SubtypePermissionDenied, 403, false, 0},
		{"rate limited", `{"code":429,"msg":"slow down"}`, 429, errs.CategoryAPI, errs.SubtypeRateLimit, 429, true, 3},
		{"corrupt snapshot", `{"code":500,"data":{"error":{"code":"MAP_CORRUPT","message":"corrupt snapshot"}}}`, 500, errs.CategoryInternal, errs.SubtypeInvalidResponse, 500, false, 0},
		{"empty Markdown", `{"code":0,"data":{"status":"ready","payload":"{\"latest\":{\"files\":[{\"markdown\":\" \"}]}}"}}`, 200, errs.CategoryInternal, errs.SubtypeInvalidResponse, 0, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(envMemoryTTEnv, "")
			f, stdout, _, reg := cmdutil.TestFactory(t, memoryTestConfig(t))
			reg.Register(&httpmock.Stub{
				Method: http.MethodPost, URL: getMemoryAPIPath, Status: tc.status, RawBody: []byte(tc.response),
				Headers: http.Header{"Content-Type": {"application/json"}, "Retry-After": {"3"}},
			})
			err := runMemoryShortcut(t, MemoryGet, []string{"+get", "--memory-key", "work_map", "--as", "user"}, f, stdout)
			problem, ok := errs.ProblemOf(err)
			require.True(t, ok, "expected typed error, got %v", err)
			require.Equal(t, tc.category, problem.Category)
			require.Equal(t, tc.subtype, problem.Subtype)
			require.Equal(t, tc.code, problem.Code)
			require.Equal(t, tc.retryable, problem.Retryable)
			require.Equal(t, tc.retry, problem.RetryAfterSeconds)
			require.Empty(t, stdout.String())
		})
	}
}

func TestWorkMapGetInvalidResponseLogID(t *testing.T) {
	for _, tc := range []struct {
		name, response, contentType string
		keys                        []string
	}{
		{name: "plain text response", response: `not JSON`, contentType: "text/plain"},
		{name: "wrong payload type", response: `{"code":0,"data":{"status":"ready","payload":{}}}`},
		{name: "missing root payload", response: `{"code":0,"data":{"status":"ready"}}`},
		{name: "missing subgraph results", response: `{"code":0,"data":{}}`, keys: []string{"projects/one"}},
		{name: "too few results", response: `{"code":0,"data":{"items":[{"sub_key":"projects/one","ok":true,"payload":"# One"}]}}`, keys: []string{"projects/one", "projects/two"}},
		{name: "wrong subgraph order", response: `{"code":0,"data":{"items":[{"sub_key":"projects/two","ok":true,"payload":"# Two"}]}}`, keys: []string{"projects/one"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(envMemoryTTEnv, "")
			f, stdout, _, reg := cmdutil.TestFactory(t, memoryTestConfig(t))
			contentType := tc.contentType
			if contentType == "" {
				contentType = "application/json"
			}
			reg.Register(&httpmock.Stub{
				Method: http.MethodPost, URL: getMemoryAPIPath, RawBody: []byte(tc.response),
				Headers: http.Header{"Content-Type": {contentType}, "X-Tt-Logid": {"log-work-map-invalid"}},
			})
			args := []string{"+get", "--memory-key", "work_map", "--as", "user"}
			for _, key := range tc.keys {
				args = append(args, "--sub-key", key)
			}
			err := runMemoryShortcut(t, MemoryGet, args, f, stdout)
			var invalid *errs.InternalError
			require.ErrorAs(t, err, &invalid)
			require.Equal(t, errs.SubtypeInvalidResponse, invalid.Subtype)
			require.Equal(t, "log-work-map-invalid", invalid.LogID)
			require.Empty(t, stdout.String())
		})
	}
}

func TestWorkMapGetValidation(t *testing.T) {
	for _, tc := range []struct {
		key   string
		args  []string
		param string
	}{
		{"work_map", []string{"--sub-key", ""}, "--sub-key"},
		{"work_map", []string{"--sub-key", "project/one", "--sub-key", ""}, "--sub-key"},
		{"work_map", []string{"--sub-key", "project/../missing"}, "--sub-key"},
		{"work_map", []string{"--sub-key", "project/a,project/b"}, "--sub-key"},
		{"work_map", []string{"--sub-key", "project/a/b/c/d/e/f"}, "--sub-key"},
		{"work_map", []string{"--payload-mode", "full"}, "--payload-mode"},
		{"work_map", []string{"--format", "pretty"}, "--format"},
		{"personal_memory_snapshot", nil, "--memory-key"},
		{"personal_memory_snapshot", []string{"--sub-key", "project/one"}, "--memory-key"},
		{"work_context_map", nil, "--memory-key"},
	} {
		t.Run(fmt.Sprintf("%s %s", tc.key, tc.args), func(t *testing.T) {
			f, stdout, _, _ := cmdutil.TestFactory(t, memoryTestConfig(t))
			args := append([]string{"+get", "--memory-key", tc.key, "--as", "user", "--dry-run"}, tc.args...)
			err := runMemoryShortcut(t, MemoryGet, args, f, stdout)
			var validation *errs.ValidationError
			require.ErrorAs(t, err, &validation)
			require.Equal(t, errs.SubtypeInvalidArgument, validation.Subtype)
			require.Equal(t, tc.param, validation.Param)
			require.Empty(t, stdout.String())
		})
	}
	t.Run("batch limit", func(t *testing.T) {
		f, stdout, _, _ := cmdutil.TestFactory(t, memoryTestConfig(t))
		args := []string{"+get", "--memory-key", "work_map", "--as", "user", "--dry-run"}
		for i := 0; i <= 50; i++ {
			args = append(args, "--sub-key", fmt.Sprintf("project_%d", i))
		}
		var validation *errs.ValidationError
		require.ErrorAs(t, runMemoryShortcut(t, MemoryGet, args, f, stdout), &validation)
		require.Equal(t, "--sub-key", validation.Param)
		require.Empty(t, stdout.String())
	})
}

func assertMemoryLaneHeader(t *testing.T, headers http.Header, want string) {
	t.Helper()
	require.Equal(t, []string{want}, headers.Values("X-Tt-Env"))
}
