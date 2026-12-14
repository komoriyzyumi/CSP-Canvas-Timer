package main

func isInkPen(extra uintptr) bool { return extra&0xffffff00 == 0xff515700 && extra&0x80 == 0 }
