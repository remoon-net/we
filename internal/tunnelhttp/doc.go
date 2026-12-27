// Package tunnelhttp provides HTTP access over a we-local tunnel listener and
// raw stream opener. It is intentionally owned by we instead of we-local so the
// latter only exposes the tunnel and Listen/OpenStream primitives.
package tunnelhttp
