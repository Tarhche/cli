// Package desktop is what the app the CLI opens with --desktop is made of,
// beneath its window: the same estate, contexts and sessions as the
// commands.
//
// They are plain services, each reaching the context the app talks to
// through a Workspace: Session (contexts, signing in and out), Resources
// (whatever package resource describes), Library (the files uploaded to the
// estate), Workloads (one's own workload), Terminals, Forwards and Files,
// which reach into workloads through Streams, and Updates, which upgrades
// the app to a newer release of tarhche. Package app is the window over
// them.
package desktop
