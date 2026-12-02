// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package memory

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"strings"

	larkcore "github.com/larksuite/oapi-sdk-go/v3/core"

	"code.byted.org/lark_search/larksuite-cli/errs"
	"code.byted.org/lark_search/larksuite-cli/shortcuts/common"
)

const (
	workMapMemoryKey    = "work_map"
	workMapHubMemoryKey = "work_context_map"
	workMapDefaultTTEnv = "ppe_memory_build_283"
	envMemoryTTEnv      = "LARKSUITE_CLI_MEMORY_TT_ENV"
	payloadModeNode     = "node"
	workMapBatchLimit   = 50
)

var workMapSubKeyPattern = regexp.MustCompile(`^[\p{L}\p{Nd}_-]+(/[\p{L}\p{Nd}_-]+){0,5}$`)

type workMapAPIData struct {
	Status  string           `json:"status"`
	Payload string           `json:"payload"`
	Error   *workMapAPIError `json:"error"`
	Items   []workMapAPIItem `json:"items"`
}

type workMapAPIItem struct {
	SubKey  string           `json:"sub_key"`
	OK      *bool            `json:"ok"`
	Payload string           `json:"payload"`
	Error   *workMapAPIError `json:"error"`
}

type workMapResult struct {
	MemoryKey string        `json:"memory_key"`
	Payload   string        `json:"payload,omitempty"`
	Items     []workMapItem `json:"items,omitempty"`
}

type workMapItem struct {
	SubKey  string        `json:"sub_key"`
	OK      bool          `json:"ok"`
	Payload string        `json:"payload,omitempty"`
	Error   *errs.Problem `json:"error,omitempty"`
}

func validateWorkMapGet(rctx *common.RuntimeContext) error {
	if rctx.Str("payload-mode") != payloadModeNode {
		return errs.NewValidationError(errs.SubtypeInvalidArgument, "--memory-key work_map requires --payload-mode node").WithParam("--payload-mode")
	}
	if rctx.Format != "" && rctx.Format != "json" {
		return errs.NewValidationError(errs.SubtypeInvalidArgument, "--memory-key work_map requires --format json").WithParam("--format")
	}
	subKeys := rctx.StrArray("sub-key")
	if rctx.Changed("sub-key") && len(subKeys) == 0 {
		return errs.NewValidationError(errs.SubtypeInvalidArgument, "--sub-key must not be empty").WithParam("--sub-key")
	}
	if len(subKeys) > workMapBatchLimit {
		return errs.NewValidationError(errs.SubtypeInvalidArgument, "--sub-key accepts at most %d values", workMapBatchLimit).WithParam("--sub-key")
	}
	for i, key := range subKeys {
		if !workMapSubKeyPattern.MatchString(key) {
			return errs.NewValidationError(errs.SubtypeInvalidArgument, "--sub-key value %d must be a relative path of 1 to 6 segments using letters, digits, underscores or hyphens", i+1).
				WithParam("--sub-key").WithHint("Use the project's or workflow's node_id from the root Markdown, or its key from the root references table.")
		}
	}
	return nil
}

func workMapHeaders() http.Header {
	lane := strings.TrimSpace(os.Getenv(envMemoryTTEnv))
	if lane == "" {
		lane = workMapDefaultTTEnv
	}
	return http.Header{"X-Tt-Env": {lane}}
}

func getWorkMap(ctx context.Context, rctx *common.RuntimeContext, body map[string]interface{}, subKeys []string) error {
	req := &larkcore.ApiReq{HttpMethod: http.MethodPost, ApiPath: getMemoryAPIPath, Body: body}
	resp, err := rctx.DoAPIWithHeadersContext(ctx, req, workMapHeaders())
	if err != nil {
		return err
	}
	logID := strings.TrimSpace(resp.Header.Get("x-tt-logid"))
	data, apiErr := rctx.ClassifyAPIResponse(resp)
	if problem, ok := errs.ProblemOf(apiErr); ok && problem.Category != errs.CategoryAPI && problem.Category != errs.CategoryNetwork {
		if problem.Subtype == errs.SubtypeInvalidResponse && problem.LogID == "" {
			problem.LogID = logID
		}
		return apiErr
	}
	if nested, ok := data["data"].(map[string]interface{}); ok {
		data = nested
	}
	var memory workMapAPIData
	raw, decodeErr := json.Marshal(data)
	if decodeErr == nil {
		decodeErr = json.Unmarshal(raw, &memory)
	}
	if decodeErr == nil && len(subKeys) > 0 && memory.hasBatchResults(apiErr, resp.StatusCode) {
		return writeWorkMapItems(rctx, subKeys, memory.Items, logID)
	}
	if requestErr := workMapRequestError(memory, resp, apiErr); requestErr != nil {
		return requestErr
	}
	if decodeErr != nil {
		return errs.NewInternalError(errs.SubtypeInvalidResponse, "Work map response does not match the Memory Hub schema").WithLogID(logID).WithCause(decodeErr)
	}
	if len(subKeys) > 0 {
		return errs.NewInternalError(errs.SubtypeInvalidResponse, "Work map response is missing subgraph results").WithLogID(logID)
	}
	if memory.Status != "ready" {
		return errs.NewInternalError(errs.SubtypeInvalidResponse, "Work map response is missing a ready root map").WithLogID(logID)
	}
	markdown, err := workMapRootMarkdown(memory.Payload, logID)
	if err != nil {
		return err
	}
	rctx.Out(workMapResult{MemoryKey: workMapMemoryKey, Payload: markdown}, nil)
	return nil
}

func (memory workMapAPIData) hasBatchResults(apiErr error, httpStatus int) bool {
	if len(memory.Items) == 0 {
		return false
	}
	if apiErr == nil {
		return true
	}
	problem, _ := errs.ProblemOf(apiErr)
	allMissing := httpStatus == http.StatusNotFound ||
		(problem != nil && (problem.Subtype == errs.SubtypeNotFound || problem.Code == http.StatusNotFound)) ||
		(memory.Error != nil && memory.Error.Code == "NODE_NOT_FOUND")
	if !allMissing {
		return false
	}
	for _, item := range memory.Items {
		if item.OK == nil || *item.OK {
			return false
		}
	}
	return true
}

func writeWorkMapItems(rctx *common.RuntimeContext, subKeys []string, entries []workMapAPIItem, logID string) error {
	if len(entries) != len(subKeys) {
		return errs.NewInternalError(errs.SubtypeInvalidResponse, "Work map response must contain one result per sub-key").WithLogID(logID)
	}
	items := make([]workMapItem, len(subKeys))
	allOK := true
	for i, entry := range entries {
		if entry.SubKey != subKeys[i] {
			return errs.NewInternalError(errs.SubtypeInvalidResponse, "Work map response sub-keys do not match the request order").WithLogID(logID)
		}
		item := workMapItem{SubKey: entry.SubKey}
		switch {
		case entry.OK != nil && *entry.OK && entry.Error == nil && strings.TrimSpace(entry.Payload) != "":
			item.OK = true
			item.Payload = entry.Payload
		case entry.OK != nil && !*entry.OK && entry.Error != nil && entry.Error.Code != "":
			item.Error, _ = errs.ProblemOf(entry.Error.classify(nil))
		default:
			item.Error = errs.NewInternalError(errs.SubtypeInvalidResponse, "Subgraph response is missing a result or non-empty Markdown").WithLogID(logID).ProblemDetail()
		}
		allOK = allOK && item.OK
		items[i] = item
	}
	result := workMapResult{MemoryKey: workMapMemoryKey, Items: items}
	if !allOK {
		return rctx.OutPartialFailure(result, nil)
	}
	rctx.Out(result, nil)
	return nil
}

func workMapRootMarkdown(payload, logID string) (string, error) {
	var viewer struct {
		Latest struct {
			Files []struct {
				Markdown string `json:"markdown"`
			} `json:"files"`
		} `json:"latest"`
	}
	if err := json.Unmarshal([]byte(payload), &viewer); err != nil {
		return "", errs.NewInternalError(errs.SubtypeInvalidResponse, "Work map root payload is not valid Viewer JSON").WithLogID(logID).WithCause(err)
	}
	if len(viewer.Latest.Files) == 0 {
		return "", errs.NewInternalError(errs.SubtypeInvalidResponse, "Work map root payload contains no Markdown files").WithLogID(logID)
	}
	pages := make([]string, 0, len(viewer.Latest.Files))
	for _, file := range viewer.Latest.Files {
		if strings.TrimSpace(file.Markdown) == "" {
			return "", errs.NewInternalError(errs.SubtypeInvalidResponse, "Work map root contains an empty Markdown file").WithLogID(logID)
		}
		pages = append(pages, file.Markdown)
	}
	return strings.Join(pages, "\n\n"), nil
}
