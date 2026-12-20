# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

"""Agent-only tool adaptations for specific upstream IDs. Never change the routing alias."""
from __future__ import annotations

from dataclasses import dataclass
from typing import TYPE_CHECKING
from urllib.parse import urlsplit

if TYPE_CHECKING:
    from .config import ModelSettings


@dataclass(frozen=True)
class ModelCompatibility:
    coordinate_scale: int | None = None
    flat_actions: bool | None = None
    omit_tool_patterns: bool = False
    constrained_planner_schema: bool = False
    repair_json_arguments: bool = False
    parallel_tool_calls: bool | None = None
    force_tool_calls: bool | None = None


# Match the entire upstream ID. A vendor or a local gateway alone does not
# identify a model's coordinate system or the server's tool decoder.
_HUB_NEMOTRON = "nvidia/nvidia/nemotron-3.5-super-vl"
_NEMOTRON = {
    "nemotron-3.5-super-vl", "nvidia/nemotron-3.5-super-vl",
    _HUB_NEMOTRON,
}
_GEMMA = {
    "gemma-4-31b-it", "google/gemma-4-31b-it", "nvidia/google/gemma-4-31b-it",
    "gemma-4-31b-it-nvfp4", "nvidia/gemma-4-31b-it-nvfp4",
}
_QWEN = {
    "qwen4-35b-a3b-nvfp4", "nvidia/qwen4-35b-a3b-nvfp4",
    "qwen4-35b-a3b", "qwen/qwen4-35b-a3b", "qwen3.6-35b-a3b",
    "qwen/qwen3.6-35b-a3b", "nvidia/qwen/qwen3.6-35b-a3b",
}


# The hosted tool grammars on these routes reject the nonblank and
# accessibility-ref regexes even with otherwise valid native tool schemas.
_PATTERN_LIMITED = {
    "moonshotai/kimi-k3.1-pro", "deepseek/deepseek-v4.1-flash-1214",
    "z-ai/glm-5.3-flash",
}


def compatibility(model: ModelSettings | None) -> ModelCompatibility:
    if model is None:
        return ModelCompatibility()
    name = model.profile_model or model.model
    provider, separator, upstream = name.partition(":")
    if model.profile_model and separator and provider in {"openai", "local", "nvidia", "nvcf", "anthropic"}:
        # The managed router supplies provider_type:upstream_id.
        name = upstream
    name = name.lower()
    nemotron = name in _NEMOTRON
    qwen = name in _QWEN
    flash_next = name == "nvidia/qwen/qwen3.8-flash-next"
    known = nemotron or qwen or name in _GEMMA or name in _PATTERN_LIMITED or flash_next
    force = model.force_tool_calls
    # The Hub decoder can run to the token cap on forced Chat tool calls.
    # A managed alias hides the hostname. Match only the Hub's full model ID
    # supplied by the router, never the provider type or the alias alone.
    managed_hub = (model.base_url == "http://host.openshell.internal:8090/v1"
                   and model.profile_model is not None and name == _HUB_NEMOTRON)
    if (force is None and nemotron and model.api == "chat"
            and (managed_hub or urlsplit(model.base_url).hostname == "inference-api.nvidia.com")):
        force = False
    scale = model.coordinate_scale
    if scale is None and (nemotron or name in _GEMMA):
        scale = 1000
    return ModelCompatibility(
        coordinate_scale=None if scale == "pixels" else scale,
        flat_actions=True if qwen and model.flat_actions is None else model.flat_actions,
        omit_tool_patterns=name in _PATTERN_LIMITED if model.omit_tool_patterns is None else model.omit_tool_patterns,
        constrained_planner_schema=(known if model.constrained_planner_schema is None
                                    else model.constrained_planner_schema),
        repair_json_arguments=known if model.repair_json_arguments is None else model.repair_json_arguments,
        force_tool_calls=force,
        parallel_tool_calls=False if nemotron and model.parallel_tool_calls is None else model.parallel_tool_calls,
    )
