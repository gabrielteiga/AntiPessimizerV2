/* Owned child for the hash-pinned original Move. No original code is included
 * here, no RTL is initialized, and only two reviewed pure routines execute. */
#include "reference_adapter_windows.c"
#include <stdio.h>
#include <stdlib.h>
#include <io.h>
#include <fcntl.h>
#include <cpuid.h>

typedef void (*MoveFunction)(const void *,void *,size_t);
enum { MOVE_SLOT=16384, MOVE_ZONE=262144 };
static const uint32_t move_sizes[]={0,1,2,3,4,7,8,9,15,16,17,31,32,33,63,64,65,95,96,127,128,129,255,256,257,511,512,1023,4095,4096,65536};
static const uint32_t move_alignments[]={0,1,7,15,16,31};
static uint32_t move_calls,move_tails;
static BOOL move_avx_available(void){
 unsigned a,b,c,d,low,high;
 if(!__get_cpuid(1,&a,&b,&c,&d) || (c&((1u<<27)|(1u<<28)))!=((1u<<27)|(1u<<28)))return FALSE;
 __asm__ volatile("xgetbv":"=a"(low),"=d"(high):"c"(0));
 (void)high;return (low&6)==6;
}
static void *move_allocate_near(unsigned char *image){
 IMAGE_NT_HEADERS64 *nt=(void *)(image+((IMAGE_DOS_HEADER *)image)->e_lfanew);
 uintptr_t cursor=((uintptr_t)image+nt->OptionalHeader.SizeOfImage+65535)&~(uintptr_t)65535;
 for(unsigned i=0;i<4096 && cursor<(uintptr_t)image+0x70000000;i++){
  MEMORY_BASIC_INFORMATION m;if(!VirtualQuery((void *)cursor,&m,sizeof(m)))return NULL;
  if(m.State==MEM_FREE && m.RegionSize>=MOVE_SLOT*2){void *p=VirtualAlloc((void *)cursor,MOVE_SLOT*2,MEM_RESERVE|MEM_COMMIT,PAGE_READWRITE);if(p)return p;}
  uintptr_t next=((uintptr_t)m.BaseAddress+m.RegionSize+65535)&~(uintptr_t)65535;if(next<=cursor)return NULL;cursor=next;
 }
 return NULL;
}
static BOOL move_write_data(unsigned char *image,uint32_t rva,const void *value,size_t bytes){
 DWORD old;if(!VirtualProtect(image+rva,bytes,PAGE_READWRITE,&old))return FALSE;
 memcpy(image+rva,value,bytes);DWORD ignored;
 return VirtualProtect(image+rva,bytes,old,&ignored);
}
static BOOL move_matrix(MoveFunction function,unsigned char *image,BOOL avx,BOOL capture){
 SYSTEM_INFO system;GetSystemInfo(&system);size_t page=system.dwPageSize;
 unsigned char *reserve=VirtualAlloc(NULL,MOVE_ZONE+page*2,MEM_RESERVE|MEM_COMMIT,PAGE_NOACCESS);
 if(!reserve)return FALSE;
 unsigned char *zone=reserve+page;DWORD old;
 if(!VirtualProtect(zone,MOVE_ZONE,PAGE_READWRITE,&old)){VirtualFree(reserve,0,MEM_RELEASE);return FALSE;}
 unsigned char *expected=malloc(MOVE_ZONE);if(!expected){VirtualFree(reserve,0,MEM_RELEASE);return FALSE;}
 BOOL valid=TRUE;uint32_t calls=0,tails=0;
 for(unsigned mode=0;mode<(avx?4u:2u) && valid;mode++){
  uint32_t flags=mode>=2;uint64_t threshold=mode==1?65:UINT64_MAX,stream=mode==3?1:UINT64_MAX;
  if(!move_write_data(image,0x1d7c80,&flags,4)||!move_write_data(image,0x1a8048,&threshold,8)||!move_write_data(image,0x1a8e78,&stream,8)){valid=FALSE;break;}
  for(unsigned s=0;s<sizeof(move_sizes)/sizeof(move_sizes[0]) && valid;s++){
   size_t count=move_sizes[s];
   for(unsigned a=0;a<sizeof(move_alignments)/sizeof(move_alignments[0]) && valid;a++){
    size_t alignment=move_alignments[a];
    for(unsigned layout=0;layout<7 && valid;layout++){
     size_t source=128+alignment,destination=66048+alignment;
     if(layout==1){source=66048+alignment;destination=128+alignment;}
     if(layout==2)destination=source-1;
     if(layout==3)destination=source+1;
     if(layout==4)destination=source;
     if(layout==5){source=MOVE_ZONE-count;destination=alignment;}
     if(layout==6){source=alignment;destination=MOVE_ZONE-count;}
     for(size_t at=0;at<MOVE_ZONE;at++)zone[at]=(unsigned char)((at*29+calls*17+(at>>8))&255);
     memcpy(expected,zone,MOVE_ZONE);memmove(expected+destination,expected+source,count);
     function(zone+source,zone+destination,count);
     if(memcmp(expected,zone,MOVE_ZONE)){fprintf(stderr,"Move mismatch mode=%u size=%zu align=%zu layout=%u\n",mode,count,alignment,layout);valid=FALSE;break;}
     calls++;
     if(mode==1 && count>=65 && destination!=source && (uint64_t)(destination-source)>=count)tails++;
     if(capture && calls%32==0 && !APReferenceFlushCapture()){valid=FALSE;break;}
    }
   }
  }
 }
 if(capture && !APReferenceFlushCapture())valid=FALSE;
 free(expected);VirtualFree(reserve,0,MEM_RELEASE);
 move_calls=calls;move_tails=tails;return valid;
}
int wmain(int argc,wchar_t **argv){
 if(argc!=3)return 2;
 _setmode(_fileno(stdin),_O_BINARY);
 unsigned char *image=(void *)LoadLibraryExW(argv[1],NULL,DONT_RESOLVE_DLL_REFERENCES);if(!image)return 3;
 BOOL avx=move_avx_available();
 /* Parent pins the file SHA before starting this child. The baseline uses the
    same private data slots/matrices, compared with CRT memmove, before patches. */
 if(!move_matrix((MoveFunction)(void *)(image+0x98c0),image,avx,FALSE))return 4;
 uint32_t baseline_calls=move_calls,baseline_tails=move_tails;
 unsigned char *memory=move_allocate_near(image);if(!memory)return 5;
 FILETIME created,exited,kernel,user;if(!GetProcessTimes(GetCurrentProcess(),&created,&exited,&kernel,&user))return 6;
 uint64_t creation=((uint64_t)created.dwHighDateTime<<32)|created.dwLowDateTime;
 printf("{\"pid\":%lu,\"created\":%llu,\"loaded\":%llu,\"allocation\":%llu,\"enter\":%llu,\"exit\":%llu,\"unwind\":%llu}\n",GetCurrentProcessId(),(unsigned long long)creation,(unsigned long long)(uintptr_t)image,(unsigned long long)(uintptr_t)memory,(unsigned long long)APReferenceEnterAddress(),(unsigned long long)APReferenceExitAddress(),(unsigned long long)APReferenceUnwindAddress());fflush(stdout);
 RUNTIME_FUNCTION functions[2][3];uint32_t sizes[2],patch_bytes[2];unsigned char patch[2][28];
 const uint32_t rvas[2]={0x98c0,0x9880},extents[2]={614,62};
 for(unsigned i=0;i<2;i++){
  unsigned char *slot=memory+i*MOVE_SLOT;
  if(fread(&sizes[i],4,1,stdin)!=1 || !sizes[i] || sizes[i]>8192 || fread(functions[i],sizeof(functions[i]),1,stdin)!=1 || fread(slot,sizes[i],1,stdin)!=1 ||
     fread(&patch_bytes[i],4,1,stdin)!=1 || patch_bytes[i]<5 || patch_bytes[i]>28 || fread(patch[i],patch_bytes[i],1,stdin)!=1)return 7;
  for(unsigned j=0;j<3;j++)if(functions[i][j].BeginAddress>=functions[i][j].EndAddress || functions[i][j].EndAddress>sizes[i] || functions[i][j].UnwindData>=sizes[i] || (j && functions[i][j].BeginAddress<functions[i][j-1].EndAddress))return 7;
  if(!APReferenceValidateMovePlan((uintptr_t)image,(uintptr_t)slot,sizes[i],functions[i],rvas[i],extents[i],17+i))return 8;
 }
 /* Instrument the selected scalar destination. The primary is called through
    its clone, so no original caller/return slot is rewritten. */
 unsigned char original[28];memcpy(original,image+0x9880,patch_bytes[1]);
 if(patch[1][0]!=0xe9)return 9;
 int32_t displacement;memcpy(&displacement,patch[1]+1,4);
 if((uintptr_t)(image+0x9880+5)+(intptr_t)displacement!=(uintptr_t)(memory+MOVE_SLOT))return 9;
 DWORD old;
 if(!VirtualProtect(memory,MOVE_SLOT*2,PAGE_EXECUTE_READ,&old)||!FlushInstructionCache(GetCurrentProcess(),memory,MOVE_SLOT*2) ||
    !RtlAddFunctionTable(functions[0],3,(DWORD64)(uintptr_t)memory)||!RtlAddFunctionTable(functions[1],3,(DWORD64)(uintptr_t)(memory+MOVE_SLOT)))return 10;
 if(!move_write_data(image,0x9880,patch[1],patch_bytes[1])||!FlushInstructionCache(GetCurrentProcess(),image+0x9880,patch_bytes[1]))return 11;
 if(!APReferenceStartMoveCapture((uintptr_t)image,argv[2]))return 12;
 if(!move_matrix((MoveFunction)(void *)memory,image,avx,TRUE)||move_calls!=baseline_calls||move_tails!=baseline_tails)return 13;
 uint32_t entries,returns,unwinds;
 if(!APReferenceFinishCapture(&entries,&returns,&unwinds)||entries!=move_calls+move_tails||returns!=entries||unwinds)return 14;
 if(!move_write_data(image,0x9880,original,patch_bytes[1])||!FlushInstructionCache(GetCurrentProcess(),image+0x9880,patch_bytes[1]) ||
    !RtlDeleteFunctionTable(functions[1])||!RtlDeleteFunctionTable(functions[0]))return 15;
 VirtualFree(memory,0,MEM_RELEASE);FreeLibrary((HMODULE)image);
 printf("{\"avx\":%s,\"modes\":%u,\"baseline_calls\":%u,\"calls\":%u,\"tail_calls\":%u,\"entries\":%u,\"returns\":%u,\"unwinds\":%u}\n",avx?"true":"false",avx?4:2,baseline_calls,move_calls,move_tails,entries,returns,unwinds);
 return 0;
}
