// SPDX-License-Identifier: MIT
#include "textflag.h"

TEXT ·DivUint32Product(SB),NOSPLIT,$48-20
	BYTE $0xd9; BYTE $0x34; BYTE $0x24
	MOVW $0x007f,28(SP)
	FLDCW 28(SP)
	MOVL $0x4f800000,44(SP)
	MOVL width+0(FP),AX
	IMULL row+4(FP),AX
	MOVL AX,32(SP)
	BYTE $0xdb; BYTE $0x44; BYTE $0x24; BYTE $0x20
	TESTL AX,AX
	JGE numerator_nonnegative
	FADDF 44(SP),F0
numerator_nonnegative:
	FMOVFP F0,32(SP)
	MOVL height+8(FP),AX
	MOVL AX,36(SP)
	BYTE $0xdb; BYTE $0x44; BYTE $0x24; BYTE $0x24
	TESTL AX,AX
	JGE denominator_nonnegative
	FADDF 44(SP),F0
denominator_nonnegative:
	BYTE $0xd8; BYTE $0x7c; BYTE $0x24; BYTE $0x20
	FMOVFP F0,ret+16(FP)
	BYTE $0xd9; BYTE $0x24; BYTE $0x24
	RET
