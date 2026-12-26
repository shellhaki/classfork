// Package virtax is an unofficial, community Go SDK for virtax, which runs
// real Linux machines on a server and can fork a running one, memory
// included.
//
// One SDK call is one call of the control API, under the API's own names:
// client.Machine.Create, client.Disk.Ready and so on. The few conveniences
// (Machine.Until, Machine.Fork, Machine.RemoveAll, Inside.Run and
// Inside.Attach) say in their doc comments which calls they make. Asking and
// waiting are separate: Create answers when virtax has taken it, and Until
// and Ready wait.
package virtax
