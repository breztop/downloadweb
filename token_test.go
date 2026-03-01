package main

import (
	"testing"
)

func sampleQuestion() *Question {
	return &Question{
		ID:            "q1",
		Answers:       []string{"Answer"},
		CaseSensitive: false,
		TrimSpace:     true,
	}
}

func TestVerifyQuestionTokenSuccess(t *testing.T) {
	secret := "12345678901234567890123456789012"
	token, err := IssueQuestionToken(sampleQuestion(), "127.0.0.1", 60, secret)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	qid, err := VerifyQuestionToken(token, " answer ", "127.0.0.1", secret)
	if err != nil {
		t.Fatalf("verify token: %v", err)
	}
	if qid != "q1" {
		t.Fatalf("unexpected question id: %s", qid)
	}
}

func TestVerifyQuestionTokenWrongAnswer(t *testing.T) {
	secret := "12345678901234567890123456789012"
	token, err := IssueQuestionToken(sampleQuestion(), "127.0.0.1", 60, secret)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	if _, err := VerifyQuestionToken(token, "wrong", "127.0.0.1", secret); err != errWrongAnswer {
		t.Fatalf("expected errWrongAnswer, got: %v", err)
	}
}

func TestVerifyQuestionTokenIPMismatch(t *testing.T) {
	secret := "12345678901234567890123456789012"
	token, err := IssueQuestionToken(sampleQuestion(), "127.0.0.1", 60, secret)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	if _, err := VerifyQuestionToken(token, "answer", "127.0.0.2", secret); err == nil {
		t.Fatal("expected ip mismatch error")
	}
}

func TestVerifyQuestionTokenExpired(t *testing.T) {
	secret := "12345678901234567890123456789012"
	token, err := IssueQuestionToken(sampleQuestion(), "127.0.0.1", -1, secret)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	if _, err := VerifyQuestionToken(token, "answer", "127.0.0.1", secret); err != errTokenExpired {
		t.Fatalf("expected errTokenExpired, got: %v", err)
	}
}
