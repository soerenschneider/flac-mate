package tui

import "charm.land/huh/v2"

func Confirm(prompt string) (bool, error) {
	var answer bool
	err := huh.NewConfirm().
		Title(prompt).
		Value(&answer).
		Run()

	return answer, err
}
