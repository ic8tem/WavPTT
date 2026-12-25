package main

import "golang.design/x/hotkey"

var hotkeyMods = []hotkey.Modifier{hotkey.ModCtrl, hotkey.ModAlt}

const hotkeyLabel = "Ctrl+Alt"

// tradotto dove viene mostrato
const hotkeyHint = "(bloccati da un altro programma)"
