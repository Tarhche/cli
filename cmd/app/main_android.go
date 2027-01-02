package main

import "github.com/wailsapp/wails/v3/pkg/application"

// init names the app's main to Wails, which runs it once Android started the
// app. wails3 would do so itself of a main in the project's root alone.
func init() {
	application.RegisterAndroidMain(main)
}
