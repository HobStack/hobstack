package main

// tellStartError shows why HobStack did not start, as a notification (nothing else of the app is up yet).
func tellStartError(err error) { osascriptNotify("HobStack did not start", err.Error()) }
