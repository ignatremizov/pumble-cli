// Package sessionapi implements the session-backed web API flow used for file
// transfer. Channel-message upload is grounded by validated request traces,
// while thread-reply and direct-message final-send shapes remain isolated here
// because they are still inferred from the web app flow.
package sessionapi
