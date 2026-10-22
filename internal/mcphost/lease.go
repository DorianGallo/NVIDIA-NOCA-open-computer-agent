// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package mcphost

import (
	"context"
	"sort"
)

func (s *ledger) relayStart(ctx context.Context, target, instance string, names []string) (string, error) {
	epoch := identifier()
	sort.Strings(names)
	servers := []any{}
	for _, n := range names {
		servers = append(servers, n)
	}
	_, err := s.transaction(ctx, func(tx *ledgerTx) (value, error) {
		old, err := tx.get("relay", target)
		if err != nil {
			return nil, err
		}
		if old != nil && number(old["expires"]) > now() {
			return nil, failure("relay_busy")
		}
		if err = tx.put("relay", target, value{"instance": instance, "epoch": epoch, "servers": servers, "expires": now() + 30}); err != nil {
			return nil, err
		}
		return nil, recoverDispatches(tx, target)
	})
	return epoch, err
}

func recoverDispatches(tx *ledgerTx, target string) error {
	calls, err := tx.rows("call")
	if err != nil {
		return err
	}
	for key, call := range calls {
		if call["target"] == target && call["state"] == "dispatching" {
			call["state"] = "unknown"
			if err := tx.put("call", key, call); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *ledger) relayTouch(ctx context.Context, target, epoch string, stop bool) error {
	_, err := s.transaction(ctx, func(tx *ledgerTx) (value, error) {
		relay, err := tx.get("relay", target)
		if err != nil || relay == nil || relay["epoch"] != epoch {
			return nil, err
		}
		relay["expires"] = now() + 30
		if stop {
			relay["expires"] = 0
		}
		return nil, tx.put("relay", target, relay)
	})
	return err
}
