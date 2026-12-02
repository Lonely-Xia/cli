// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package memory

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"

	"code.byted.org/lark_search/larksuite-cli/internal/core"
	clie2e "code.byted.org/lark_search/larksuite-cli/tests/cli_e2e"
)

func TestWorkMapDryRun(t *testing.T) {
	t.Setenv("LARKSUITE_CLI_CONFIG_DIR", t.TempDir())
	t.Setenv("LARKSUITE_CLI_APP_ID", "")
	t.Setenv("LARKSUITE_CLI_APP_SECRET", "")
	t.Setenv("LARKSUITE_CLI_BRAND", "")
	t.Setenv("LARKSUITE_CLI_USER_ACCESS_TOKEN", "")
	t.Setenv("LARKSUITE_CLI_TENANT_ACCESS_TOKEN", "")
	t.Setenv("LARKSUITE_CLI_NO_UPDATE_NOTIFIER", "1")
	t.Setenv("LARKSUITE_CLI_NO_SKILLS_NOTIFIER", "1")
	require.NoError(t, core.SaveMultiAppConfig(&core.MultiAppConfig{
		Apps: []core.AppConfig{{
			AppId: "work_map_test", AppSecret: core.PlainSecret("test_secret"),
			Brand: core.BrandFeishu, DefaultAs: core.AsUser,
			Users: []core.AppUser{{UserOpenId: "ou_work_map_test"}},
		}},
	}))

	for _, tc := range []struct {
		name, lane string
		keys       []string
		args       []string
	}{
		{name: "root", lane: "ppe_memory_build_283"},
		{name: "subgraphs in request order", lane: "ppe_memory_build_283", keys: []string{"projects/reading", "workflows/oncall"}},
		{name: "explicit lane", lane: "another_ppe_lane", args: []string{"--payload-mode", "node"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("LARKSUITE_CLI_MEMORY_TT_ENV", "")
			if tc.lane != "ppe_memory_build_283" {
				t.Setenv("LARKSUITE_CLI_MEMORY_TT_ENV", tc.lane)
			}
			args := append([]string{"memory", "+get", "--memory-key", "work_map", "--dry-run"}, tc.args...)
			for _, key := range tc.keys {
				args = append(args, "--sub-key", key)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			result, err := clie2e.RunCmd(ctx, clie2e.Request{Args: args, DefaultAs: "user", Format: "json"})
			require.NoError(t, err)
			result.AssertExitCode(t, 0)
			call := gjson.Get(result.Stdout, "api.0")
			require.Equal(t, "POST", call.Get("method").String())
			require.Equal(t, "/open-apis/search/v2/memory_hub/get_memory", call.Get("url").String())
			require.Equal(t, tc.lane, gjson.Get(result.Stdout, "headers.X-Tt-Env").String())
			require.Equal(t, "work_context_map", call.Get("body.memory_key").String())
			require.Equal(t, "node", call.Get("body.payload_mode").String())
			require.False(t, call.Get("body.variant_key").Exists())
			keys := call.Get("body.sub_keys")
			if len(tc.keys) == 0 {
				require.False(t, keys.Exists())
				return
			}
			require.Equal(t, tc.keys, workMapDryRunSubKeys(keys))
		})
	}

	t.Run("rejects other keys", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		result, err := clie2e.RunCmd(ctx, clie2e.Request{
			Args:      []string{"memory", "+get", "--memory-key", "personal_memory_snapshot", "--dry-run"},
			DefaultAs: "user", Format: "json",
		})
		require.NoError(t, err)
		result.AssertExitCode(t, 2)
		require.Empty(t, result.Stdout)
		require.Equal(t, "--memory-key", gjson.Get(result.Stderr, "error.param").String())
	})
}

func workMapDryRunSubKeys(keys gjson.Result) []string {
	var result []string
	for _, key := range keys.Array() {
		result = append(result, key.String())
	}
	return result
}
