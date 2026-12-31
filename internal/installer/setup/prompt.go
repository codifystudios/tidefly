package setup

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

type prompter struct {
	in       *bufio.Reader
	out      io.Writer
	terminal bool
	yes      bool
	secret   func() (string, error)
}

func newPrompter(opts Options, yes bool) *prompter {
	return &prompter{
		in:       bufio.NewReader(opts.In),
		out:      opts.Out,
		terminal: opts.Terminal,
		yes:      yes,
		secret:   opts.Secret,
	}
}

func stdin() (bool, func() (string, error)) {
	fd := int(os.Stdin.Fd())
	return term.IsTerminal(fd), func() (string, error) {
		b, err := term.ReadPassword(fd)
		return string(b), err
	}
}

func (p *prompter) printf(format string, args ...any) {
	_, _ = fmt.Fprintf(p.out, format, args...)
}

func (p *prompter) line() (string, error) {
	s, err := p.in.ReadString('\n')
	if err != nil && (!errors.Is(err, io.EOF) || s == "") {
		return "", fmt.Errorf("no answer: %w", err)
	}
	return strings.TrimSpace(s), nil
}

// ask returns the answer, or def for an empty one.
func (p *prompter) ask(question, def string) (string, error) {
	if def == "" {
		p.printf("%s: ", question)
	} else {
		p.printf("%s [%s]: ", question, def)
	}
	answer, err := p.line()
	if answer == "" {
		answer = def
	}
	return answer, err
}

// confirm asks yes or no. With --yes it takes def.
func (p *prompter) confirm(question string, def bool) (bool, error) {
	if p.yes {
		return def, nil
	}
	hint := "y/N"
	if def {
		hint = "Y/n"
	}
	for {
		p.printf("%s [%s]: ", question, hint)
		answer, err := p.line()
		if err != nil {
			return false, err
		}
		switch strings.ToLower(answer) {
		case "":
			return def, nil
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		}
	}
}

// password asks twice and shows neither, until both are the same.
func (p *prompter) password(question string) (string, error) {
	read := func(q string) (string, error) {
		p.printf("%s: ", q)
		s, err := p.secret()
		p.printf("\n")
		return s, err
	}
	for range 3 {
		first, err := read(question)
		if err != nil {
			return "", err
		}
		second, err := read("Repeat it")
		if err != nil {
			return "", err
		}
		if first == second {
			return first, nil
		}
		p.printf("The passwords differ, once more.\n")
	}
	return "", errors.New("the passwords differ")
}

// enter waits for the Enter key or for ctx.
func (p *prompter) enter(ctx context.Context, message string) error {
	p.printf("%s", message)
	done := make(chan error, 1)
	go func() {
		_, err := p.line()
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
