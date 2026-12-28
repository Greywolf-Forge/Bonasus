// SPDX-License-Identifier: MIT





	BYTE $0xdd; BYTE $0x54; BYTE $0x24; BYTE $0x28


	MOVL 44(SP),AX
	ANDL $0x7fffffff,AX
	CMPL AX,$0x3ff00000
	JNE ciacos_finite_interior
	CMPL 40(SP),$0
	JNE ciacos_finite_interior
	BYTE $0xdd; BYTE $0xd8
	MOVL 44(SP),AX
	TESTL $0x80000000,AX
	JZ ciacos_positive_one
	BYTE $0xd9; BYTE $0xeb
	JMP ciacos_precision_tail
ciacos_positive_one:
	BYTE $0xd9; BYTE $0xee
	JMP ciacos_precision_tail
ciacos_finite_interior:
	BYTE $0xd9; BYTE $0xe8
	BYTE $0xd8; BYTE $0xc1
	BYTE $0xd9; BYTE $0xe8
	BYTE $0xd8; BYTE $0xe2
	BYTE $0xde; BYTE $0xc9
	FSQRT
	BYTE $0xd9; BYTE $0xc9
	FPATAN
ciacos_precision_tail:


	BYTE $0x9b; BYTE $0xdf; BYTE $0xe0
	TESTW $0x20,AX
	JZ ciacos_angle_ready
	BYTE $0xdd; BYTE $0x5c; BYTE $0x24; BYTE $0x28


	BYTE $0xd9; BYTE $0xeb
	BYTE $0xdd; BYTE $0x5c; BYTE $0x24; BYTE $0x30
	BYTE $0x9b
	FMOVD 40(SP),F0
ciacos_angle_ready:
	FLDCW 28(SP)
