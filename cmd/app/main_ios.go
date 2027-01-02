package main

import "C"

// WailsIOSMain is what Wails runs the app by once iOS started it. wails3
// would export it itself of a main in the project's root alone.
//
//export WailsIOSMain
func WailsIOSMain() {
	main()
}
