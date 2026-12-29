package main

import (
 "testing"
 "time"
)

func TestRandomInviteTokenIsUniqueAndURLSafe(t *testing.T) {
 first,err:=randomInviteToken();if err!=nil{t.Fatal(err)}
 second,err:=randomInviteToken();if err!=nil{t.Fatal(err)}
 if len(first)!=36 {t.Fatalf("token length = %d, want 36",len(first))}
 if first==second {t.Fatal("generated duplicate invite tokens")}
 for _,r:=range first { if !(r>='0'&&r<='9'||r>='a'&&r<='f') {t.Fatalf("token contains non-hex character %q",r)} }
}

func TestOneYearFrom(t *testing.T) {
 start:=time.Date(2026,12,29,12,0,0,0,time.UTC)
 got:=oneYearFrom(start)
 want:=time.Date(2027,12,29,12,0,0,0,time.UTC)
 if !got.Equal(want){t.Fatalf("oneYearFrom() = %v, want %v",got,want)}
}
