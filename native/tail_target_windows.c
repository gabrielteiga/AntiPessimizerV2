/* Owned, unmodified Win64 target. Tail transfers leave the original return slot
 * and all six ABI arguments in place. No profiler imports or callbacks. */
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <stdint.h>
#include <stdlib.h>
#include <wchar.h>
#define TINY_LEAF(name, body) __asm__( \
 ".text\n .globl " #name "\n .def " #name "; .scl 2; .type 32; .endef\n" \
 ".seh_proc " #name "\n " #name ":\n .seh_endprologue\n" body "\n ret\n .seh_endproc\n");
TINY_LEAF(APTinyRet,"")
TINY_LEAF(APTinyNop,"nop")
TINY_LEAF(APTinyZero,"xorl %eax,%eax")
TINY_LEAF(APTinyAdd,"leal 1(%rcx),%eax")
TINY_LEAF(APTinyCallerRBP,"movq %rbp,%rax")
TINY_LEAF(APTinyCallerRSP,"movq %rsp,%rax")
extern uint64_t APCheckTinyCallerContext(void);
__asm__(
 ".text\n .globl APCheckTinyCallerContext\n .def APCheckTinyCallerContext; .scl 2; .type 32; .endef\n"
 ".seh_proc APCheckTinyCallerContext\n APCheckTinyCallerContext:\n pushq %rbp\n .seh_pushreg %rbp\n subq $48,%rsp\n .seh_stackalloc 48\n .seh_endprologue\n"
 "leaq -8(%rsp),%rax\n movq %rax,32(%rsp)\n call APTinyCallerRSP\n cmpq 32(%rsp),%rax\n jne .Ltiny_context_bad\n"
 "movabsq $0x123456789abcdef0,%rbp\n call APTinyCallerRBP\n cmpq %rbp,%rax\n jne .Ltiny_context_bad\n movl $1,%eax\n jmp .Ltiny_context_done\n"
 ".Ltiny_context_bad:\n xorl %eax,%eax\n .Ltiny_context_done:\n addq $48,%rsp\n popq %rbp\n ret\n .seh_endproc\n"
);
TINY_LEAF(APTinyNeighbor,"movl $123,%eax")
TINY_LEAF(APTinyApplicationBreak,"int3")
extern void APTinyRet(void),APTinyNop(void),APTinyApplicationBreak(void);
extern uint32_t APTinyZero(void),APTinyAdd(uint32_t),APTinyNeighbor(void);
static BOOL check_tiny;
static volatile LONG app_break_count;
static LONG CALLBACK application_break(EXCEPTION_POINTERS *exception){
 uintptr_t address=(uintptr_t)APTinyApplicationBreak;
 if(exception->ExceptionRecord->ExceptionCode!=EXCEPTION_BREAKPOINT ||
    (uintptr_t)exception->ExceptionRecord->ExceptionAddress!=address)return EXCEPTION_CONTINUE_SEARCH;
 exception->ContextRecord->Rip=address+1;
 InterlockedIncrement(&app_break_count);
 return EXCEPTION_CONTINUE_EXECUTION;
}
enum { AP_TAIL_EXCEPTION=0xe0424243u };
static DWORD tail_delay_ms;
static DWORD tail_indirect_mode;
extern uint64_t APTailStart(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
extern uint64_t APTailIndirectStart(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
extern uint64_t APTailConditionalStart(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
extern uint64_t APTailConditionalDirect(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
extern uint64_t APTailFramedIndirect(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
extern uint64_t APTailFramedStack(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
extern uint64_t APTailAbsoluteAddress(void);
extern uint64_t APTailMiddle(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
extern uint64_t APTailR9Start(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
extern uint64_t APTailR10Start(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
extern uint64_t APTailRAXStart(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
extern uint64_t APTailRegisterChoice(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
extern uint64_t APTailLiteralStart(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
extern uint64_t APTailLiteralChoice(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
extern uint64_t APTailFramedLiteral(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
extern uint64_t APTailFramedChoice(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
extern uint64_t APTailBiasedChoice(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
extern uint64_t APTailSavedStack(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
extern uint64_t APTailSavedChoice(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
typedef uint64_t (*TailEntry)(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
TailEntry tail_entries[]={APTailFramedStack,APTailIndirectStart,APTailConditionalStart,APTailFramedIndirect,APTailConditionalDirect,
 APTailR10Start,APTailRAXStart,APTailRegisterChoice,APTailLiteralStart,APTailLiteralChoice,APTailFramedLiteral,APTailR9Start,
 APTailFramedChoice,APTailBiasedChoice,APTailSavedStack,APTailSavedChoice};
extern uint64_t APTailCheckSaved(TailEntry,uint64_t);
static const uint64_t __attribute__((used)) tail_saved_vector[2]={UINT64_C(0x123456789abcdef0),UINT64_C(0xfedcba9876543210)};
__asm__(
 ".text\n .globl APTailCheckSaved\n .def APTailCheckSaved; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailCheckSaved\n APTailCheckSaved:\n pushq %rbp\n .seh_pushreg %rbp\n pushq %rbx\n .seh_pushreg %rbx\n subq $104,%rsp\n .seh_stackalloc 104\n movdqu %xmm6,48(%rsp)\n .seh_savexmm %xmm6,48\n .seh_endprologue\n"
 "movq %rcx,%rax\n movq %rdx,%rcx\n movl $2,%edx\n movl $3,%r8d\n movl $5,%r9d\n movq $7,32(%rsp)\n movq $11,40(%rsp)\n"
 "movabsq $0x1122334455667788,%rbx\n movabsq $0x8877665544332211,%rbp\n movdqu tail_saved_vector(%rip),%xmm6\n call *%rax\n"
 "movabsq $0x1122334455667788,%r10\n cmpq %r10,%rbx\n jne .Ltail_saved_bad\n movabsq $0x8877665544332211,%r10\n cmpq %r10,%rbp\n jne .Ltail_saved_bad\n"
 "movdqu tail_saved_vector(%rip),%xmm0\n pcmpeqb %xmm6,%xmm0\n pmovmskb %xmm0,%ecx\n cmpl $65535,%ecx\n jne .Ltail_saved_bad\n jmp .Ltail_saved_done\n"
 ".Ltail_saved_bad:\n movabsq $0xdeadbeefdeadbeef,%rax\n .Ltail_saved_done:\n movdqu 48(%rsp),%xmm6\n addq $104,%rsp\n popq %rbx\n popq %rbp\n ret\n .seh_endproc\n"
);
extern uint64_t APTailRecursive(uint64_t,uint64_t),APTailRecursiveStep(uint64_t,uint64_t),APTailCatch(void);
__attribute__((noinline)) uint64_t APTailWork(uint64_t n,uint64_t a,uint64_t b,uint64_t c,uint64_t d,uint64_t e){
 volatile uint64_t value=n;
 if(value==1002)RaiseException(AP_TAIL_EXCEPTION,0,0,NULL);
 if(tail_delay_ms)Sleep(tail_delay_ms);
 return value+a+b+c+d+e;
}
LONG APTailFilter(EXCEPTION_POINTERS *p,void *frame){
 (void)frame;return p && p->ExceptionRecord->ExceptionCode==AP_TAIL_EXCEPTION?EXCEPTION_EXECUTE_HANDLER:EXCEPTION_CONTINUE_SEARCH;
}
static volatile uint64_t __attribute__((used)) tail_literal_sentinel=0x12345678;
__asm__(
 ".text\n .globl APTailAbsoluteAddress\n .def APTailAbsoluteAddress; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailAbsoluteAddress\n APTailAbsoluteAddress:\n"
 "pushq %rbx\n .seh_pushreg %rbx\n"
 "pushq %rsi\n .seh_pushreg %rsi\n"
 "pushq %rdi\n .seh_pushreg %rdi\n"
 "pushq %rbp\n .seh_pushreg %rbp\n"
 "pushq %r12\n .seh_pushreg %r12\n"
 "pushq %r13\n .seh_pushreg %r13\n"
 "pushq %r14\n .seh_pushreg %r14\n"
 "pushq %r15\n .seh_pushreg %r15\n"
 ".seh_endprologue\n movabsq tail_literal_sentinel,%rax\n cmpq $0x12345678,%rax\n jne .Lliteral_bad\n movabsq %rax,tail_literal_sentinel\n"
 "movabsq $APTailMiddle,%rax\n"
 "movabsq $APTailMiddle,%rbx\n cmpq %rax,%rbx\n jne .Lliteral_bad\n"
 "movabsq $APTailMiddle,%rsi\n cmpq %rax,%rsi\n jne .Lliteral_bad\n"
 "movabsq $APTailMiddle,%rdi\n cmpq %rax,%rdi\n jne .Lliteral_bad\n"
 "movabsq $APTailMiddle,%rbp\n cmpq %rax,%rbp\n jne .Lliteral_bad\n"
 "movabsq $APTailMiddle,%r12\n cmpq %rax,%r12\n jne .Lliteral_bad\n"
 "movabsq $APTailMiddle,%r13\n cmpq %rax,%r13\n jne .Lliteral_bad\n"
 "movabsq $APTailMiddle,%r14\n cmpq %rax,%r14\n jne .Lliteral_bad\n"
 "movabsq $APTailMiddle,%r15\n cmpq %rax,%r15\n jne .Lliteral_bad\n"
 "jmp .Lliteral_restore\n .Lliteral_bad:\n xorq %rax,%rax\n .Lliteral_restore:\n"
 "popq %r15\n"
 "popq %r14\n"
 "popq %r13\n"
 "popq %r12\n"
 "popq %rbp\n"
 "popq %rdi\n"
 "popq %rsi\n"
 "popq %rbx\n"
 "ret\n .seh_endproc\n"
);
__asm__(
 ".text\n .globl APTailR9Start\n .def APTailR9Start; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailR9Start\n APTailR9Start:\n .seh_endprologue\n addq $1,%rcx\n leaq APTailMiddle(%rip),%r9\n jmp *%r9\n .seh_endproc\n"
);
__asm__(
 ".text\n .globl APTailR10Start\n .def APTailR10Start; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailR10Start\n APTailR10Start:\n .seh_endprologue\n addq $1,%rcx\n leaq APTailMiddle(%rip),%r10\n jmp *%r10\n .seh_endproc\n"
);
__asm__(
 ".text\n .globl APTailRAXStart\n .def APTailRAXStart; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailRAXStart\n APTailRAXStart:\n .seh_endprologue\n addq $1,%rcx\n leaq APTailMiddle(%rip),%rax\n jmp *%rax\n .seh_endproc\n"
);
__asm__(
 ".text\n .globl APTailRegisterChoice\n .def APTailRegisterChoice; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailRegisterChoice\n APTailRegisterChoice:\n .seh_endprologue\n addq $1,%rcx\n testb $1,%cl\n leaq APTailMiddle(%rip),%rax\n leaq APTailAlternative(%rip),%r10\n cmovne %r10,%rax\n jmp *%rax\n .seh_endproc\n"
);
__asm__(
 ".text\n .globl APTailLiteralStart\n .def APTailLiteralStart; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailLiteralStart\n APTailLiteralStart:\n .seh_endprologue\n addq $1,%rcx\n movabsq $APTailMiddle,%r10\n jmp *%r10\n .seh_endproc\n"
);
__asm__(
 ".text\n .globl APTailLiteralChoice\n .def APTailLiteralChoice; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailLiteralChoice\n APTailLiteralChoice:\n .seh_endprologue\n addq $1,%rcx\n testb $1,%cl\n movabsq $APTailMiddle,%rax\n movabsq $APTailAlternative,%r10\n cmovne %r10,%rax\n jmp *%rax\n .seh_endproc\n"
);
__asm__(
 ".text\n .globl APTailFramedLiteral\n .def APTailFramedLiteral; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailFramedLiteral\n APTailFramedLiteral:\n pushq %rbx\n .seh_pushreg %rbx\n subq $32,%rsp\n .seh_stackalloc 32\n .seh_endprologue\n movabsq $APTailFramedRBP,%rax\n addq $32,%rsp\n popq %rbx\n jmp *%rax\n .seh_endproc\n"
);
__asm__(
 ".text\n .globl APTailFramedStack\n .def APTailFramedStack; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailFramedStack\n APTailFramedStack:\n pushq %rbx\n .seh_pushreg %rbx\n subq $32,%rsp\n .seh_stackalloc 32\n .seh_endprologue\n"
 "movq %rcx,%rbx\n addq $32,%rsp\n popq %rbx\n jmp APTailFramedRBP\n .seh_endproc\n"
 ".globl APTailFramedIndirect\n .def APTailFramedIndirect; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailFramedIndirect\n APTailFramedIndirect:\n pushq %rbx\n .seh_pushreg %rbx\n subq $32,%rsp\n .seh_stackalloc 32\n .seh_endprologue\n"
 "movq %rcx,%rbx\n leaq APTailFramedRBP(%rip),%r11\n addq $32,%rsp\n popq %rbx\n jmp *%r11\n .seh_endproc\n"
 ".globl APTailFramedChoice\n .def APTailFramedChoice; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailFramedChoice\n APTailFramedChoice:\n pushq %rbx\n .seh_pushreg %rbx\n subq $32,%rsp\n .seh_stackalloc 32\n .seh_endprologue\n"
 "testb $1,%cl\n leaq APTailFramedRBP(%rip),%r11\n leaq APTailFramedRBPAlternative(%rip),%r10\n cmovne %r10,%r11\n"
 "addq $32,%rsp\n popq %rbx\n jmp *%r11\n .seh_endproc\n"
 ".globl APTailBiasedChoice\n .def APTailBiasedChoice; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailBiasedChoice\n APTailBiasedChoice:\n pushq %rbp\n .seh_pushreg %rbp\n subq $64,%rsp\n .seh_stackalloc 64\n leaq 32(%rsp),%rbp\n .seh_setframe %rbp,32\n .seh_endprologue\n"
 "testb $1,%cl\n leaq APTailFramedRBP(%rip),%rax\n leaq APTailFramedRBPAlternative(%rip),%r10\n cmovne %r10,%rax\n"
 "leaq 32(%rbp),%rsp\n popq %rbp\n jmp *%rax\n .seh_endproc\n"
 ".globl APTailSavedStack\n .def APTailSavedStack; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailSavedStack\n APTailSavedStack:\n subq $72,%rsp\n .seh_stackalloc 72\n movq %rbx,48(%rsp)\n .seh_savereg %rbx,48\n movdqu %xmm6,32(%rsp)\n .seh_savexmm %xmm6,32\n .seh_endprologue\n"
 "movl $7,%ebx\n pxor %xmm6,%xmm6\n leaq APTailFramedRBP(%rip),%r11\n movdqu 32(%rsp),%xmm6\n movq 48(%rsp),%rbx\n addq $72,%rsp\n jmp *%r11\n .seh_endproc\n"
 ".globl APTailSavedChoice\n .def APTailSavedChoice; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailSavedChoice\n APTailSavedChoice:\n pushq %rbp\n .seh_pushreg %rbp\n subq $64,%rsp\n .seh_stackalloc 64\n leaq 32(%rsp),%rbp\n .seh_setframe %rbp,32\n movq %rbx,16(%rbp)\n .seh_savereg %rbx,48\n movdqu %xmm6,(%rbp)\n .seh_savexmm %xmm6,32\n .seh_endprologue\n"
 "movl $7,%ebx\n pxor %xmm6,%xmm6\n testb $1,%cl\n leaq APTailFramedRBP(%rip),%r11\n leaq APTailFramedRBPAlternative(%rip),%r10\n cmovne %r10,%r11\n"
 "movdqu (%rbp),%xmm6\n movq 16(%rbp),%rbx\n leaq 32(%rbp),%rsp\n popq %rbp\n jmp *%r11\n .seh_endproc\n"
 ".globl APTailFramedRBPAlternative\n .def APTailFramedRBPAlternative; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailFramedRBPAlternative\n APTailFramedRBPAlternative:\n pushq %rbp\n .seh_pushreg %rbp\n subq $64,%rsp\n .seh_stackalloc 64\n leaq 32(%rsp),%rbp\n .seh_setframe %rbp,32\n .seh_endprologue\n"
 "movq %rcx,-16(%rbp)\n movq -16(%rbp),%rcx\n leaq 32(%rbp),%rsp\n popq %rbp\n jmp APTailStart\n .seh_endproc\n"
 ".globl APTailFramedRBP\n .def APTailFramedRBP; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailFramedRBP\n APTailFramedRBP:\n pushq %rbp\n .seh_pushreg %rbp\n subq $64,%rsp\n .seh_stackalloc 64\n leaq 32(%rsp),%rbp\n .seh_setframe %rbp,32\n .seh_endprologue\n"
 "movq %rcx,-16(%rbp)\n movq -16(%rbp),%rcx\n leaq 32(%rbp),%rsp\n popq %rbp\n jmp APTailStart\n .seh_endproc\n"
 ".text\n .globl APTailStart\n .def APTailStart; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailStart\n APTailStart:\n .seh_endprologue\n addq $1,%rcx\n jmp APTailMiddle\n .seh_endproc\n"
 ".globl APTailIndirectStart\n .def APTailIndirectStart; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailIndirectStart\n APTailIndirectStart:\n .seh_endprologue\n"
 "addq $1,%rcx\n leaq APTailMiddle(%rip),%r11\n jmp *%r11\n .seh_endproc\n"
 ".globl APTailConditionalStart\n .def APTailConditionalStart; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailConditionalStart\n APTailConditionalStart:\n .seh_endprologue\n"
 "addq $1,%rcx\n testb $1,%cl\n leaq APTailMiddle(%rip),%r11\n leaq APTailAlternative(%rip),%r10\n"
 "cmovne %r10,%r11\n jmp *%r11\n .seh_endproc\n"
 ".globl APTailConditionalDirect\n .def APTailConditionalDirect; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailConditionalDirect\n APTailConditionalDirect:\n .seh_endprologue\n"
 "addq $1,%rcx\n testb $1,%cl\n jne APTailAlternative\n jmp APTailMiddle\n .seh_endproc\n"
 ".globl APTailMiddle\n .def APTailMiddle; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailMiddle\n APTailMiddle:\n .seh_endprologue\n addq $2,%rcx\n jmp APTailWork\n .seh_endproc\n"
 ".globl APTailAlternative\n .def APTailAlternative; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailAlternative\n APTailAlternative:\n .seh_endprologue\n addq $2,%rcx\n jmp APTailWork\n .seh_endproc\n"
 ".globl APTailRecursive\n .def APTailRecursive; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailRecursive\n APTailRecursive:\n .seh_endprologue\n testq %rcx,%rcx\n jz .Ltail_done\n subq $1,%rcx\n jmp APTailRecursiveStep\n"
 ".Ltail_done:\n leaq 123(%rdx),%rax\n ret\n .seh_endproc\n"
 ".globl APTailRecursiveStep\n .def APTailRecursiveStep; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailRecursiveStep\n APTailRecursiveStep:\n .seh_endprologue\n addq $1,%rdx\n jmp APTailRecursive\n .seh_endproc\n"
 ".globl APTailCatch\n .def APTailCatch; .scl 2; .type 32; .endef\n"
 ".seh_proc APTailCatch\n APTailCatch:\n subq $56,%rsp\n .seh_stackalloc 56\n .seh_endprologue\n"
 ".Ltail_try:\n movl $999,%ecx\n movl $2,%edx\n movl $3,%r8d\n movl $5,%r9d\n movq $7,32(%rsp)\n movq $11,40(%rsp)\n"
 "movl tail_indirect_mode(%rip),%eax\n leaq tail_entries(%rip),%r11\n call *(%r11,%rax,8)\n nop\n"
 ".Ltail_end:\n xorl %eax,%eax\n addq $56,%rsp\n ret\n"
 ".Ltail_catch:\n movl $903,%eax\n addq $56,%rsp\n ret\n"
 ".seh_handler __C_specific_handler,@except\n .seh_handlerdata\n .long 1\n"
 ".rva .Ltail_try,.Ltail_end,APTailFilter,.Ltail_catch\n .text\n .seh_endproc\n"
);
static HANDLE barrier;
static uint32_t iterations=10;
static DWORD WINAPI worker(void *unused){
 (void)unused;if(WaitForSingleObject(barrier,5000)!=WAIT_OBJECT_0)return 1;
 for(uint32_t i=0;i<iterations;i++){
  if(check_tiny==2){
   if(APCheckTinyCallerContext()!=1)return 6;
   APTinyApplicationBreak();
  }else if(check_tiny){
   APTinyRet();APTinyNop();
   if(APTinyZero()!=0 || APTinyAdd(i)!=i+1 || APTinyNeighbor()!=123)return 6;
   APTinyApplicationBreak();
  }
  if(tail_indirect_mode>=8 && tail_indirect_mode<=10 && APTailAbsoluteAddress()!=(uint64_t)(uintptr_t)APTailMiddle)return 8;
  uint64_t result;
  result=tail_indirect_mode>=14?APTailCheckSaved(tail_entries[tail_indirect_mode],i+10):tail_entries[tail_indirect_mode](i+10,2,3,5,7,11);
  uint64_t expected=tail_indirect_mode==11?(uint64_t)i+36+(uint64_t)(uintptr_t)APTailMiddle:(uint64_t)i+41;
  if(result!=expected)return 2;
 }
 if(APTailRecursive(5,0)!=128)return 3;
 if(APTailCatch()!=903)return 4;
 return 0;
}
int wmain(int argc,wchar_t **argv){
 uint32_t threads=3;
 for(int i=1;i<argc;i+=2){
  if(i+1>=argc)return 2;
  if(!wcscmp(argv[i],L"--threads"))threads=(uint32_t)wcstoul(argv[i+1],NULL,10);
  else if(!wcscmp(argv[i],L"--delay-ms"))tail_delay_ms=(DWORD)wcstoul(argv[i+1],NULL,10);
  else if(!wcscmp(argv[i],L"--iterations"))iterations=(uint32_t)wcstoul(argv[i+1],NULL,10);
  else if(!wcscmp(argv[i],L"--check-tiny"))check_tiny=(BOOL)wcstoul(argv[i+1],NULL,10);
  else if(!wcscmp(argv[i],L"--indirect"))tail_indirect_mode=(DWORD)wcstoul(argv[i+1],NULL,10);
  else return 2;
 }
 if(tail_delay_ms>5000||tail_indirect_mode>=sizeof(tail_entries)/sizeof(tail_entries[0])||!threads||threads>16||!iterations||iterations>100)return 2;
 void *application_handler=check_tiny?AddVectoredExceptionHandler(0,application_break):NULL;
 if(check_tiny && !application_handler)return 7;
 barrier=CreateEventW(NULL,TRUE,FALSE,NULL);if(!barrier)return 3;
 HANDLE handles[16];DWORD result=0;
 for(uint32_t i=0;i<threads;i++){handles[i]=CreateThread(NULL,0,worker,NULL,0,NULL);if(!handles[i])return 3;}
 SetEvent(barrier);
 for(uint32_t i=0;i<threads;i++){
  DWORD code=1;if(WaitForSingleObject(handles[i],10000)!=WAIT_OBJECT_0)return 4;
  GetExitCodeThread(handles[i],&code);CloseHandle(handles[i]);result|=code;
 }
 CloseHandle(barrier);
 if(check_tiny && (!RemoveVectoredExceptionHandler(application_handler) || (uint32_t)app_break_count!=threads*iterations))return 7;
 return result?5:0;
}
