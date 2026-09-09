// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package tui

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math/big"
)

var sandboxAdjectives = []string{
	"accelerated", "aerial", "aurora", "brisk", "cosmic", "cuda", "daring", "ember",
	"fermi", "flux", "geforce", "glimmer", "grace", "jolly", "kinetic", "luminous",
	"nimble", "nvlink", "peppy", "radiant",
}

var sandboxNouns = []string{
	"beam", "chip", "cluster", "comet", "core", "daemon", "fabric", "falcon",
	"forge", "galaxy", "kernel", "launchpad", "nebula", "photon", "pipeline", "quantum",
	"raven", "rocket", "stream", "tensor",
}

type NameGenerator struct {
	pick func(int) int
}

func NewNameGenerator() *NameGenerator {
	return &NameGenerator{
		pick: cryptoIndex,
	}
}

func NewNameGeneratorWithSeed(seed int64) *NameGenerator {
	counter := uint64(0)
	return &NameGenerator{
		pick: func(limit int) int {
			index := seededIndex(seed, counter, limit)
			counter++
			return index
		},
	}
}

func cryptoIndex(limit int) int {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(limit)))
	if err != nil {
		panic(fmt.Sprintf("crypto random index: %v", err))
	}
	return int(n.Int64())
}

func seededIndex(seed int64, counter uint64, limit int) int {
	var input [16]byte
	binary.LittleEndian.PutUint64(input[:8], uint64(seed))
	binary.LittleEndian.PutUint64(input[8:], counter)
	sum := sha256.Sum256(input[:])
	return int(binary.LittleEndian.Uint64(sum[:8]) % uint64(limit))
}

func (g *NameGenerator) SandboxName() string {
	adjective := sandboxAdjectives[g.pick(len(sandboxAdjectives))]
	noun := sandboxNouns[g.pick(len(sandboxNouns))]
	// OpenShell v0.0.106 limits sandbox names to 19 characters. Four-character
	// word stems keep names recognizable while an independent 32-bit suffix
	// makes collisions vanishingly unlikely; the sandbox manager still checks
	// its local registry before accepting the result.
	suffix := g.pick(1 << 32)
	return fmt.Sprintf("%s-%s-%08x", nameStem(adjective), nameStem(noun), suffix)
}

func nameStem(value string) string {
	if len(value) <= 4 {
		return value
	}
	return value[:4]
}
