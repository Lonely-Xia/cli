// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package memory

import "code.byted.org/lark_search/larksuite-cli/shortcuts/common"

const (
	memoryService = "memory"
	memoryScope   = "memory:hub"
)

// Shortcuts returns the work map shortcut under the Memory domain.
func Shortcuts() []common.Shortcut {
	return []common.Shortcut{MemoryGet}
}
