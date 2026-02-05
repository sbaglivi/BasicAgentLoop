package main

import (
	"bufio"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
)

// Sends an email to the selected recipient, with provided subject and content
func sendEmail(recipient, subject, content string) error {
	fmt.Printf("To: %s\nSubject: %s\n%s\n", recipient, subject, content)
	if rand.Float64() > 0.5 {
		return errors.New("failed to send email: could not connect to server")
	}

	return nil
}

// Sends the user a message, with a given priority level (should be 1 <= priority <= 5). Returns the user response
func notifyUser(message string, priority int) string {
	fmt.Printf("Assistant [%d]: %s\n", priority, message)
	reader := bufio.NewReader(os.Stdin)
	fmt.Print("Enter text: ")
	for {
		text, err := reader.ReadString('\n')
		if err != nil {
			panic(err)
		}
		if trimmed := strings.TrimSpace(text); trimmed == "" {
			continue
		}
		return text
	}
}

// Signals the end of the task
func endTask() {
	fmt.Println("assistant ended task")
}

// Get the email address of an individual through his name
func getEmail(name string) string {
	return strings.ReplaceAll(name, " ", "_") + "@mail.it"
}
