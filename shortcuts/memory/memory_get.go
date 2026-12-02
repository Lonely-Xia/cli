// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package memory

import (
	"context"
	"strings"

	"code.byted.org/lark_search/larksuite-cli/errs"
	"code.byted.org/lark_search/larksuite-cli/shortcuts/common"
)

const getMemoryAPIPath = "/open-apis/search/v2/memory_hub/get_memory"

// MemoryGet reads the current user's work map or its referenced subgraphs.
var MemoryGet = common.Shortcut{
	Service:     memoryService,
	Command:     "+get",
	Description: "Read the current user's work map and its project or workflow subgraphs.",
	Risk:        "read",
	Scopes:      []string{memoryScope},
	AuthTypes:   []string{"user"},
	HasFormat:   true,
	Tips: []string{
		"Example: lark-cli memory +get --memory-key work_map --as user",
		"Example: lark-cli memory +get --memory-key work_map --sub-key projects/map-protocol --as user",
		"Tip: For work_map, read the root first. Repeat --sub-key to read up to 50 relevant subgraphs. If the user supplies a source link to summarize, open it directly.",
		"Tip: work_map defaults to " + workMapDefaultTTEnv + "; " + envMemoryTTEnv + " overrides the lane.",
	},
	Flags: []common.Flag{
		{Name: "memory-key", Desc: "work map key (work_map)", Required: true},
		{Name: "payload-mode", Default: payloadModeNode, Desc: "work map payload mode (node)"},
		{Name: "sub-key", Type: "string_array", Desc: "work_map subgraph key (repeat for multiple subgraphs)"},
	},
	Validate: func(_ context.Context, rctx *common.RuntimeContext) error {
		if strings.TrimSpace(rctx.Str("memory-key")) != workMapMemoryKey {
			return errs.NewValidationError(errs.SubtypeInvalidArgument, "--memory-key must be work_map").WithParam("--memory-key")
		}
		return validateWorkMapGet(rctx)
	},
	DryRun: func(_ context.Context, rctx *common.RuntimeContext) *common.DryRunAPI {
		return common.NewDryRunAPI().
			POST(getMemoryAPIPath).
			Desc("Read the work map").
			Body(buildWorkMapBody(rctx)).
			Set("headers", map[string]string{"X-Tt-Env": workMapHeaders().Get("X-Tt-Env")})
	},
	Execute: func(ctx context.Context, rctx *common.RuntimeContext) error {
		return getWorkMap(ctx, rctx, buildWorkMapBody(rctx), rctx.StrArray("sub-key"))
	},
}

func buildWorkMapBody(rctx *common.RuntimeContext) map[string]interface{} {
	body := map[string]interface{}{
		"memory_key":   workMapHubMemoryKey,
		"payload_mode": payloadModeNode,
	}
	if subKeys := rctx.StrArray("sub-key"); len(subKeys) > 0 {
		body["sub_keys"] = subKeys
	}
	return body
}
