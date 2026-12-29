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

func TestCustomerTariffAmount(t *testing.T) {
 tests:=[]struct{plan string;count,want int64}{
  {"private",1,1000},{"private",3,3000},{"full",1,2000},{"full",3,6000},
 }
 for _,tt:=range tests {got,err:=customerTariffAmount(tt.plan,tt.count);if err!=nil{t.Fatalf("%s/%d: %v",tt.plan,tt.count,err)};if got!=tt.want{t.Fatalf("%s/%d = %d, want %d",tt.plan,tt.count,got,tt.want)}}
}
func TestCustomerTariffAmountRejectsInvalidInput(t *testing.T) {
 for _,tt:=range []struct{plan string;count int64}{{"private",0},{"full",9223372036854776},{"other",1}} {
  if _,err:=customerTariffAmount(tt.plan,tt.count);err==nil{t.Fatalf("expected error for %s/%d",tt.plan,tt.count)}
 }
}

func TestIsAdminInviteToken(t *testing.T) {
	valid := "0123456789abcdef0123456789abcdef0123"
	if !isAdminInviteToken(valid) {
		t.Fatal("valid 36-character lowercase hex invite token rejected")
	}
	for _, token := range []string{
		"ref_123456",
		"123456",
		"0123456789abcdef0123456789abcdef012G",
		"0123456789ABCDEF0123456789ABCDEF0123",
	} {
		if isAdminInviteToken(token) {
			t.Fatalf("non-WHO'S CHAT token accepted as admin invite: %q", token)
		}
	}
}
