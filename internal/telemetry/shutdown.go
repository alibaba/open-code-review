// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package telemetry

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
)

// Shutdown flushes and shuts down all initialized providers.
// It should be called before process exit to ensure buffered data is exported.
// Concurrent calls are serialized so each shutdown callback runs at most once.
func Shutdown(ctx context.Context) error {
	lifecycleMu.Lock()
	defer lifecycleMu.Unlock()

	s := providerState.Load()
	if s == nil || len(s.shutdownFuncs) == 0 {
		return nil
	}

	funcs := s.shutdownFuncs

	// Detach lifecycle and metric state before invoking shutdown callbacks so
	// concurrent readers see telemetry as disabled and cannot lazily recreate
	// instruments against a closing MeterProvider.
	shutdownFuncs = nil
	meterProvider = nil
	tracerProvider = nil
	providerState.Store(&lifecycleState{
		serviceName: s.serviceName,
	})
	resetMetricsCache()

	var errs []error
	for _, fn := range funcs {
		if err := fn(ctx); err != nil {
			errs = append(errs, err)
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("telemetry shutdown: %w", errors.Join(errs...))
	}
	return nil
}

// ShutdownWithTimeout creates a timeout context and calls Shutdown.
func ShutdownWithTimeout(ctx context.Context, timeout time.Duration) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := Shutdown(cctx); err != nil {
		fmt.Fprintf(os.Stderr, "[ocr] WARNING: telemetry shutdown error: %v\n", err)
	}
}
