//go:build !windows && !darwin

package main

import "fmt"

func main() { fmt.Println("Work Log is a Windows app. Build with GOOS=windows.") }
