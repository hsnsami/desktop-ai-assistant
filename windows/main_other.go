//go:build !windows

// AI’a Sor'un Windows arayüzü yalnızca Windows'ta çalışır; bu dosya biçim testlerinin başka
// sistemlerde (Mac'te) derlenebilmesi içindir.
package main

import "fmt"

func main() { fmt.Println("AI’a Sor Windows arayüzü yalnızca Windows'ta çalışır.") }
