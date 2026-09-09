// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package vm

import (
	"fmt"
	"io"
)

const progressReportEveryBytes = 5 * 1024 * 1024

func copyWithProgress(dst io.Writer, src io.Reader, total int64, label string, progress func(string)) (int64, error) {
	if progress == nil {
		return io.Copy(dst, src)
	}

	buf := make([]byte, 32*1024)
	var written int64
	nextReport := int64(progressReportEveryBytes)
	for {
		nr, er := src.Read(buf)
		if nr > 0 {
			nw, ew := dst.Write(buf[:nr])
			if nw < 0 || nw > nr {
				nw = 0
				if ew == nil {
					ew = errInvalidWrite
				}
			}
			written += int64(nw)
			if written >= nextReport {
				progress(formatByteProgress(label, written, total))
				for written >= nextReport {
					nextReport += progressReportEveryBytes
				}
			}
			if ew != nil {
				return written, ew
			}
			if nr != nw {
				return written, io.ErrShortWrite
			}
		}
		if er != nil {
			if er != io.EOF {
				return written, er
			}
			break
		}
	}
	progress(formatByteProgress(label, written, total))
	return written, nil
}

var errInvalidWrite = fmt.Errorf("invalid write result")

func formatByteProgress(label string, current, total int64) string {
	if total > 0 {
		percent := float64(current) * 100 / float64(total)
		return fmt.Sprintf("%s: %s / %s (%.0f%%)", label, formatBytes(current), formatBytes(total), percent)
	}
	return fmt.Sprintf("%s: %s", label, formatBytes(current))
}

func formatBytes(value int64) string {
	const unit = 1024
	if value < unit {
		return fmt.Sprintf("%d B", value)
	}
	div := int64(unit)
	exp := 0
	for n := value / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(value)/float64(div), "KMGTPE"[exp])
}
