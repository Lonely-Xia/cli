// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package memory

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"

	clie2e "code.byted.org/lark_search/larksuite-cli/tests/cli_e2e"
)

// Opt-in read-only test against a user whose work map is already initialized.
func TestWorkMapGetLive(t *testing.T) {
	if os.Getenv("TEST_MEMORY_WORK_MAP_PROTOCOL") != "1" {
		t.Skip("set TEST_MEMORY_WORK_MAP_PROTOCOL=1 after the work map protocol is deployed")
	}
	clie2e.SkipWithoutUserToken(t)
	get := func(t *testing.T, extra ...string) gjson.Result {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		args := append([]string{"memory", "+get", "--memory-key", "work_map"}, extra...)
		result, err := clie2e.RunCmd(ctx, clie2e.Request{Args: args, DefaultAs: "user", Format: "json"})
		require.NoError(t, err)
		if result.ExitCode != 0 {
			t.Fatalf("work map read failed: type=%q subtype=%q code=%q log_id=%q",
				gjson.Get(result.Stderr, "error.type").String(),
				gjson.Get(result.Stderr, "error.subtype").String(),
				gjson.Get(result.Stderr, "error.code").Raw,
				gjson.Get(result.Stderr, "error.log_id").String())
		}
		require.True(t, gjson.Get(result.Stdout, "ok").Bool(), "work map read must report success")
		data := gjson.Get(result.Stdout, "data")
		require.Equal(t, "work_map", data.Get("memory_key").String())
		return data
	}
	t.Run("root", func(t *testing.T) {
		data := get(t)
		require.True(t, strings.TrimSpace(data.Get("payload").String()) != "", "root should contain Markdown")
		require.False(t, data.Get("items").Exists())
	})
	t.Run("subgraph", func(t *testing.T) {
		key := os.Getenv("TEST_MEMORY_WORK_MAP_SUB_KEY")
		if key == "" {
			t.Skip("set TEST_MEMORY_WORK_MAP_SUB_KEY to a current user's work map subgraph key")
		}
		data := get(t, "--sub-key", key)
		items := data.Get("items").Array()
		require.Len(t, items, 1)
		require.True(t, items[0].Get("sub_key").String() == key, "result should match the requested key")
		require.True(t, items[0].Get("ok").Bool())
		require.True(t, strings.TrimSpace(items[0].Get("payload").String()) != "", "subgraph should contain Markdown")
	})
}
