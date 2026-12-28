// SPDX-License-Identifier: MIT
#include "textflag.h"

TEXT ·MotionBlurSection(SB),NOSPLIT,$48-80
 BYTE $0xd9; BYTE $0x34; BYTE $0x24
 MOVW $0x007f,28(SP)
 FLDCW 28(SP)
 FMOVF dx+8(FP),F0
 FMULF inverse+16(FP),F0
 FMOVF dy+12(FP),F0
 FMULF inverse+16(FP),F0
 FPATAN
 BYTE $0xd9; BYTE $0xc0
 BYTE $0xd9; BYTE $0xff
 FMOVFP F0,32(SP)
 BYTE $0xd9; BYTE $0xfe
 MOVQ lateral+24(FP),SI
 LEAQ points+32(FP),DI
 MOVL $6,AX
motionBlurSectionLoop:
 FMOVF 32(SP),F0
 FMULF (SI),F0
 FADDF x+0(FP),F0
 FMOVFP F0,(DI)
 BYTE $0xd9; BYTE $0xc0
 FMULF (SI),F0
 FADDF y+4(FP),F0
 FMOVFP F0,4(DI)
 ADDQ $4,SI
 ADDQ $8,DI
 DECL AX
 JNZ motionBlurSectionLoop
 BYTE $0xdd; BYTE $0xd8
 BYTE $0xd9; BYTE $0x24; BYTE $0x24
 RET
