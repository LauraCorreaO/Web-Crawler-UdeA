package logger

import (
	"fmt"
	"log"
	"os"
)

// Logger interface para logging
type Logger interface {
	Info(msg string, args ...interface{})
	Error(msg string, err error, args ...interface{})
	Debug(msg string, args ...interface{})
}

// SimpleLogger implementación simple de Logger
type SimpleLogger struct {
	level    string
	infoLog  *log.Logger
	errorLog *log.Logger
	debugLog *log.Logger
}

// New crea una nueva instancia del logger
func New(level string) Logger {
	return &SimpleLogger{
		level:    level,
		infoLog:  log.New(os.Stdout, "[INFO] ", log.LstdFlags),
		errorLog: log.New(os.Stderr, "[ERROR] ", log.LstdFlags),
		debugLog: log.New(os.Stdout, "[DEBUG] ", log.LstdFlags),
	}
}

// Info registra un mensaje informativo
func (l *SimpleLogger) Info(msg string, args ...interface{}) {
	if l.shouldLog("info") {
		if len(args) > 0 {
			l.infoLog.Println(msg + " " + FormatArgs(args...))
		} else {
			l.infoLog.Println(msg)
		}
	}
}

// Error registra un mensaje de error
func (l *SimpleLogger) Error(msg string, err error, args ...interface{}) {
	if l.shouldLog("error") {
		full := msg
		if err != nil {
			full += ": " + err.Error()
		}
		if len(args) > 0 {
			full += " " + FormatArgs(args...)
		}
		l.errorLog.Println(full)
	}
}

// Debug registra un mensaje de debug
func (l *SimpleLogger) Debug(msg string, args ...interface{}) {
	if l.shouldLog("debug") {
		if len(args) > 0 {
			l.debugLog.Println(msg + " " + FormatArgs(args...))
		} else {
			l.debugLog.Println(msg)
		}
	}
}

// shouldLog determina si se debe registrar según el nivel
func (l *SimpleLogger) shouldLog(level string) bool {
	levels := map[string]int{
		"debug": 0,
		"info":  1,
		"error": 2,
	}

	currentLevel := levels[l.level]
	requestedLevel := levels[level]

	return requestedLevel >= currentLevel
}

// FormatArgs formatea argumentos para logging estructurado
func FormatArgs(args ...interface{}) string {
	if len(args) == 0 {
		return ""
	}

	var result string
	for i := 0; i < len(args); i += 2 {
		if i+1 < len(args) {
			result += fmt.Sprintf("%v=%v ", args[i], args[i+1])
		} else {
			result += fmt.Sprintf("%v ", args[i])
		}
	}
	return result
}
