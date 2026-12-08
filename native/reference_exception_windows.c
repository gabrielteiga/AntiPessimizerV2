/* Isolated child for the pinned original Delphi DLL. It owns the original
 * worker's fixed pipe, initializes the real RTL and never patches source code.
 * Parent verifies the pinned DLL SHA; derived cases change unwind metadata only. */
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <wchar.h>
#include <io.h>
#include <fcntl.h>
#define PSAPI_VERSION 2
#include <psapi.h>
#include <tlhelp32.h>

uintptr_t reference_target;
static volatile LONG caught,bad;
static DWORD observed_exception;
static BOOL worker_mode,nested_mode,cost_mode,endurance_mode,normal_only_mode,allocator_mode;
static unsigned endurance_seconds;
typedef struct {uint64_t qpc,call_ticks,private_bytes,working_set_bytes,user_100ns,kernel_100ns;uint32_t calls,handles;} ReferenceResourceSample;
static ReferenceResourceSample *resource_samples[2];
enum { COST_TRIALS=5, COST_PAIRS=20, COST_WARMUP_PAIRS=5 };
typedef struct {uint64_t baseline_ticks,instrumented_ticks;BOOL baseline_first;} ReferenceCostTrial;
static ReferenceCostTrial cost_trials[COST_TRIALS];
static uint64_t cost_frequency,cost_affinity;
static unsigned nested_depth,max_nested_depth;
extern uintptr_t APReferenceCall(void *);
static DWORD measurement_thread;
static volatile LONG typed_exceptions;
static HANDLE reference_server;
static HANDLE *reference_client;
static uintptr_t reference_image;
static uint32_t reference_pair;
static BOOL reference_malformed;
static BOOL (*reference_flush)(void);
static BOOL reference_exception_class(const EXCEPTION_RECORD *record,char name[64]){
 if(record->NumberParameters!=7 || !record->ExceptionInformation[1])return FALSE;
 HANDLE self=GetCurrentProcess();
 uintptr_t vmt=0,short_string=0;
 unsigned char length=0;
 if(!ReadProcessMemory(self,(const void *)record->ExceptionInformation[1],&vmt,sizeof(vmt),NULL) || vmt<136 ||
    !ReadProcessMemory(self,(const void *)(vmt-136),&short_string,sizeof(short_string),NULL) ||
    !ReadProcessMemory(self,(const void *)short_string,&length,sizeof(length),NULL) || !length || length>=64 ||
    !ReadProcessMemory(self,(const void *)(short_string+1),name,length,NULL))return FALSE;
 name[length]='\0';return TRUE;
}
static LONG CALLBACK reference_typed_exception(EXCEPTION_POINTERS *p){
 const EXCEPTION_RECORD *r=p->ExceptionRecord;
 DWORD error=GetLastError();
 if(r->ExceptionCode==EXCEPTION_ACCESS_VIOLATION){
  uintptr_t address=r->NumberParameters>=2?(uintptr_t)r->ExceptionInformation[1]:0;
  fprintf(stderr,"typed reference access violation: pair=%u malformed=%d tid=%lu rip=%llx address=%llx image=%llx target=%llx rsp=%llx rbp=%llx\n",
      reference_pair,reference_malformed,GetCurrentThreadId(),(unsigned long long)p->ContextRecord->Rip,(unsigned long long)address,
      (unsigned long long)reference_image,(unsigned long long)reference_target,(unsigned long long)p->ContextRecord->Rsp,(unsigned long long)p->ContextRecord->Rbp);
 }
 if(GetCurrentThreadId()==measurement_thread && r->ExceptionCode==0x0eedfadeu){
  char name[64];
  BOOL known=reference_exception_class(r,name);
  if(!known || strcmp(name,"EReadError")){
   fprintf(stderr,"unexpected Delphi exception: pair=%u malformed=%d class=%s params=%lu flags=%lx raise_site=%llx object=%llx image=%llx target=%llx\n",
       reference_pair,reference_malformed,known?name:"unreadable",r->NumberParameters,r->ExceptionFlags,
       r->NumberParameters?(unsigned long long)r->ExceptionInformation[0]:0,
       r->NumberParameters>=2?(unsigned long long)r->ExceptionInformation[1]:0,
       (unsigned long long)reference_image,(unsigned long long)reference_target);
   InterlockedExchange(&bad,1);
  }
  InterlockedIncrement(&typed_exceptions);
 }
 SetLastError(error);return EXCEPTION_CONTINUE_SEARCH;
}
static HANDLE original_worker(unsigned char *image){
 union {FARPROC proc;LONG (WINAPI *query)(HANDLE,ULONG,PVOID,ULONG,PULONG);} nt;
 nt.proc=GetProcAddress(GetModuleHandleW(L"ntdll.dll"),"NtQueryInformationThread");if(!nt.proc)return NULL;
 HANDLE snapshot=CreateToolhelp32Snapshot(TH32CS_SNAPTHREAD,0);if(snapshot==INVALID_HANDLE_VALUE)return NULL;
 THREADENTRY32 entry={0};entry.dwSize=sizeof(entry);HANDLE found=NULL;
 for(BOOL more=Thread32First(snapshot,&entry);more;more=Thread32Next(snapshot,&entry)){
  if(entry.th32OwnerProcessID!=GetCurrentProcessId() || entry.th32ThreadID==GetCurrentThreadId())continue;
  HANDLE h=OpenThread(THREAD_QUERY_INFORMATION|SYNCHRONIZE,FALSE,entry.th32ThreadID);if(!h)continue;
  uintptr_t start=0;
  if(nt.query(h,9,&start,sizeof(start),NULL)>=0 && start==(uintptr_t)(image+0x191700)){found=h;break;}
  CloseHandle(h);
 }
 CloseHandle(snapshot);return found;
}

LONG APReferenceFilter(EXCEPTION_POINTERS *p,void *frame){
 (void)frame;
 if(!p)return EXCEPTION_CONTINUE_SEARCH;
 DWORD code=p->ExceptionRecord->ExceptionCode;
 if(code!=0x0eedfadeu)return EXCEPTION_CONTINUE_SEARCH;
 if(worker_mode)fprintf(stderr,"Delphi exception escaped the typed handler: pair=%u malformed=%d flags=%lx\n",reference_pair,reference_malformed,p->ExceptionRecord->ExceptionFlags);
 if(p->ExceptionRecord->NumberParameters!=7 || !p->ExceptionRecord->ExceptionInformation[1])InterlockedExchange(&bad,1);
 observed_exception=code;InterlockedIncrement(&caught);
 /* Reenter the unchanged Delphi constructor while the outer exception search
  * and its physical frame are still active. Each level raises/catches another
  * real Delphi exception, then also requires a normal constructor return. */
 if(nested_mode && nested_depth<3){
  nested_depth++;if(nested_depth>max_nested_depth)max_nested_depth=nested_depth;
  LONG before=caught;
  if(APReferenceCall(NULL)!=0 || caught!=before+(LONG)(4-nested_depth))InterlockedExchange(&bad,1);
  _Alignas(16) unsigned char object[128]={0};
  if(APReferenceCall(object)!=(uintptr_t)object || object[8]!=1 || *(uintptr_t *)(object+16))InterlockedExchange(&bad,1);
  nested_depth--;
 }
 return EXCEPTION_EXECUTE_HANDLER;
}
__asm__(
 ".text\n .globl APReferenceCall\n .def APReferenceCall; .scl 2; .type 32; .endef\n"
 ".seh_proc APReferenceCall\n APReferenceCall:\n subq $40,%rsp\n .seh_stackalloc 40\n .seh_endprologue\n"
 ".Lreference_try_begin:\n xorl %edx,%edx\n call *reference_target(%rip)\n nop\n .Lreference_try_end:\n addq $40,%rsp\n ret\n"
 ".Lreference_catch:\n xorl %eax,%eax\n addq $40,%rsp\n ret\n"
 ".seh_handler __C_specific_handler,@except\n .seh_handlerdata\n .long 1\n"
 ".rva .Lreference_try_begin,.Lreference_try_end,APReferenceFilter,.Lreference_catch\n .text\n .seh_endproc\n"
);
typedef struct {OVERLAPPED connect;uint32_t command;} WorkerRequest;
static WorkerRequest worker_request;
static HANDLE command_ready,command_done;
static DWORD command_status;
static BOOL command_stop;
static DWORD send_worker_command(WorkerRequest *request){
 DWORD transferred=0;
 if(WaitForSingleObject(request->connect.hEvent,5000)!=WAIT_OBJECT_0 || !GetOverlappedResult(reference_server,&request->connect,&transferred,FALSE))return 1;
 OVERLAPPED write={0};write.hEvent=CreateEventW(NULL,TRUE,FALSE,NULL);if(!write.hEvent)return 1;
 uint32_t packet[2]={4,request->command};
 BOOL ok=WriteFile(reference_server,packet,sizeof(packet),&transferred,&write);
 if(!ok && GetLastError()==ERROR_IO_PENDING)ok=WaitForSingleObject(write.hEvent,5000)==WAIT_OBJECT_0 && GetOverlappedResult(reference_server,&write,&transferred,FALSE);
 CloseHandle(write.hEvent);return ok && transferred==sizeof(packet)?0:1;
}
static DWORD WINAPI command_sender(void *unused){
 (void)unused;
 if(!SetEvent(command_done))return 1; /* Loader thread initialization is complete. */
 for(;;){
  if(WaitForSingleObject(command_ready,INFINITE)!=WAIT_OBJECT_0)return 1;
  if(command_stop)return 0;
  command_status=send_worker_command(&worker_request);
  if(!SetEvent(command_done))return 1;
 }
}
static BOOL worker_call(BOOL malformed){
 reference_malformed=malformed;
 if(!DisconnectNamedPipe(reference_server) && GetLastError()!=ERROR_PIPE_NOT_CONNECTED)return FALSE;
 worker_request=(WorkerRequest){0};worker_request.command=malformed?2:0;
 worker_request.connect.hEvent=CreateEventW(NULL,TRUE,FALSE,NULL);if(!worker_request.connect.hEvent)return FALSE;
 BOOL connected=ConnectNamedPipe(reference_server,&worker_request.connect);
 if(!connected && GetLastError()!=ERROR_IO_PENDING){CloseHandle(worker_request.connect.hEvent);return FALSE;}
 if(!SetEvent(command_ready))return FALSE;
 LONG before=caught,exceptions_before=typed_exceptions;
 uintptr_t result=APReferenceCall(NULL);
 if(WaitForSingleObject(command_done,5000)!=WAIT_OBJECT_0){TerminateProcess(GetCurrentProcess(),25);return FALSE;}
 BOOL ok=CloseHandle(worker_request.connect.hEvent);
 if(*reference_client==INVALID_HANDLE_VALUE || !CloseHandle(*reference_client))ok=FALSE;
 *reference_client=INVALID_HANDLE_VALUE;
 return ok && !command_status && !result && caught==before && typed_exceptions==exceptions_before+(malformed?1:0) && !bad;
}
/* The pinned .data table contains the allocator/free/realloc trio. Never use
 * a CRT free or infer an unrelated destructor. All buffers stay in this child. */
static int32_t (*reference_free)(void *);
static uint64_t allocator_allocations,allocator_frees,allocator_bytes;
static BOOL allocator_pair(uint32_t pair){
 static const uint32_t sizes[]={1,15,16,31,32,63,64,127,255,511,1024,2048,2600,2601,4096,65536};
 void *blocks[2]={NULL,NULL};uint32_t lengths[2]={0,0};
 for(unsigned k=0;k<2;k++){
  lengths[k]=sizes[(pair*2+k)%16];
  blocks[k]=(void *)APReferenceCall((void *)(uintptr_t)lengths[k]);
  if(!blocks[k] || ((uintptr_t)blocks[k]&15))return FALSE;
  MEMORY_BASIC_INFORMATION region;
  if(VirtualQuery(blocks[k],&region,sizeof(region))!=sizeof(region) || region.State!=MEM_COMMIT ||
     (region.Protect&(PAGE_GUARD|PAGE_NOACCESS)) || !(region.Protect&(PAGE_READWRITE|PAGE_WRITECOPY)) ||
     (uintptr_t)blocks[k]-(uintptr_t)region.BaseAddress+lengths[k]>region.RegionSize)return FALSE;
  if(k && (uintptr_t)blocks[0]<(uintptr_t)blocks[1]+lengths[1] && (uintptr_t)blocks[1]<(uintptr_t)blocks[0]+lengths[0])return FALSE;
  memset(blocks[k],(int)(0x31+k+pair%113),lengths[k]);
  allocator_allocations++;allocator_bytes+=lengths[k];
 }
 for(unsigned k=0;k<2;k++){
  const unsigned char *data=blocks[k];
  for(uint32_t i=0;i<lengths[k];i++)if(data[i]!=(unsigned char)(0x31+k+pair%113))return FALSE;
 }
 for(unsigned k=0;k<2;k++){
  if(reference_free(blocks[k]))return FALSE;
  allocator_frees++;
  for(unsigned live=k+1;live<2;live++){
   const unsigned char *data=blocks[live];
   for(uint32_t i=0;i<lengths[live];i++)if(data[i]!=(unsigned char)(0x31+live+pair%113))return FALSE;
  }
 }
 return TRUE;
}
static BOOL pairs(uint32_t count){
 for(uint32_t i=0;i<count;i++){
  if(reference_flush && i && i%32==0 && !reference_flush())return FALSE;
  if(allocator_mode){if(!allocator_pair(i))return FALSE;continue;}
  if(worker_mode){reference_pair=i+1;if(!worker_call(FALSE)||!worker_call(TRUE))return FALSE;continue;}
  _Alignas(16) unsigned char object[128]={0};
  if(APReferenceCall(object)!=(uintptr_t)object || object[8]!=1 || *(uintptr_t *)(object+16))return FALSE;
  if(normal_only_mode){
   memset(object,0,sizeof(object));
   if(APReferenceCall(object)!=(uintptr_t)object || object[8]!=1 || *(uintptr_t *)(object+16))return FALSE;
   continue;
  }
  LONG before=caught;
  if(APReferenceCall(NULL)!=0 || caught!=before+(nested_mode?4:1) || nested_depth)return FALSE;
 }
 return TRUE;
}
/* Every trial does identical normal/fault pairs in the same process. Draining
 * happens outside QPC brackets, with fewer than 32 pairs in each timed block. */
static BOOL reference_cost(uintptr_t original,uintptr_t clone){
 LARGE_INTEGER frequency;
 if(!QueryPerformanceFrequency(&frequency)||frequency.QuadPart<=0)return FALSE;
 cost_frequency=(uint64_t)frequency.QuadPart;
 reference_target=clone;
 if(!pairs(COST_WARMUP_PAIRS)||!reference_flush())return FALSE;
 for(unsigned trial=0;trial<COST_TRIALS;trial++){
  ReferenceCostTrial *sample=&cost_trials[trial];sample->baseline_first=trial%2==0;
  for(unsigned pass=0;pass<2;pass++){
   BOOL baseline=(pass==0)==sample->baseline_first;
   reference_target=baseline?original:clone;
   LARGE_INTEGER begin,end;
   if(!QueryPerformanceCounter(&begin)||!pairs(COST_PAIRS)||!QueryPerformanceCounter(&end)||end.QuadPart<=begin.QuadPart)return FALSE;
   uint64_t elapsed=(uint64_t)(end.QuadPart-begin.QuadPart);
   if(baseline)sample->baseline_ticks=elapsed;else sample->instrumented_ticks=elapsed;
   if(!baseline && !reference_flush())return FALSE;
  }
 }
 reference_target=clone;
 return TRUE;
}
static BOOL reference_resource_sample(ReferenceResourceSample *sample,uint32_t calls,uint64_t ticks){
 LARGE_INTEGER now;PROCESS_MEMORY_COUNTERS_EX memory={0};DWORD handles=0;FILETIME created,exited,kernel,user;memory.cb=sizeof(memory);
 if(!QueryPerformanceCounter(&now)||now.QuadPart<=0||!GetProcessHandleCount(GetCurrentProcess(),&handles)||
    !GetProcessMemoryInfo(GetCurrentProcess(),(PROCESS_MEMORY_COUNTERS *)&memory,sizeof(memory)) ||
    !GetProcessTimes(GetCurrentProcess(),&created,&exited,&kernel,&user))return FALSE;
 *sample=(ReferenceResourceSample){(uint64_t)now.QuadPart,ticks,(uint64_t)memory.PrivateUsage,(uint64_t)memory.WorkingSetSize,((uint64_t)user.dwHighDateTime<<32)|user.dwLowDateTime,((uint64_t)kernel.dwHighDateTime<<32)|kernel.dwLowDateTime,calls,handles};return TRUE;
}
static BOOL reference_endurance(uintptr_t original,uintptr_t clone){
 LARGE_INTEGER frequency;if(!QueryPerformanceFrequency(&frequency)||frequency.QuadPart<=0)return FALSE;
 cost_frequency=(uint64_t)frequency.QuadPart;
 for(unsigned mode=0;mode<2;mode++){
  resource_samples[mode]=calloc(endurance_seconds+1,sizeof(ReferenceResourceSample));
  if(!resource_samples[mode])return FALSE;
  size_t bytes=(endurance_seconds+1)*sizeof(ReferenceResourceSample);
  for(size_t page=0;page<bytes;page+=4096)((volatile unsigned char *)resource_samples[mode])[page]=0;
 }
 reference_target=clone;if(!pairs(COST_WARMUP_PAIRS)||!reference_flush())return FALSE;
 for(unsigned mode=0;mode<2;mode++){
  ReferenceResourceSample *samples=resource_samples[mode];
  reference_target=mode?clone:original;
  if(!reference_resource_sample(samples,0,0))return FALSE;
  uint64_t ticks=0;
  for(unsigned second=0;second<endurance_seconds;second++){
   LARGE_INTEGER begin,end;if(!QueryPerformanceCounter(&begin)||!pairs(15)||!QueryPerformanceCounter(&end)||end.QuadPart<=begin.QuadPart)return FALSE;
   ticks+=(uint64_t)(end.QuadPart-begin.QuadPart);
   if(mode && !reference_flush())return FALSE;
   uint64_t deadline=samples[0].qpc+(uint64_t)(second+1)*cost_frequency;
   for(;;){LARGE_INTEGER now;if(!QueryPerformanceCounter(&now))return FALSE;if((uint64_t)now.QuadPart>=deadline)break;
    uint64_t remaining=deadline-(uint64_t)now.QuadPart;Sleep((DWORD)((remaining*1000+cost_frequency-1)/cost_frequency));}
   if(!reference_resource_sample(&samples[second+1],(second+1)*30,ticks))return FALSE;
   if((second+1)%60==0)fprintf(stderr,"reference Delphi endurance: mode=%s seconds=%u calls=%u private=%llu handles=%u\n",mode?"instrumented":"baseline",second+1,samples[second+1].calls,(unsigned long long)samples[second+1].private_bytes,samples[second+1].handles);
  }
 }
 reference_target=clone;return TRUE;
}
static void *allocate_near(unsigned char *image){
 IMAGE_NT_HEADERS64 *nt=(IMAGE_NT_HEADERS64 *)(image+((IMAGE_DOS_HEADER *)image)->e_lfanew);
 uintptr_t cursor=((uintptr_t)image+nt->OptionalHeader.SizeOfImage+0xffff)&~(uintptr_t)0xffff;
 uintptr_t end=(uintptr_t)image+0x70000000;
 for(unsigned i=0;i<4096 && cursor<end;i++){
  MEMORY_BASIC_INFORMATION m;if(!VirtualQuery((void *)cursor,&m,sizeof(m)))return NULL;
  if(m.State==MEM_FREE && m.RegionSize>=16384){void *p=VirtualAlloc((void *)cursor,16384,MEM_RESERVE|MEM_COMMIT,PAGE_READWRITE);if(p)return p;}
  uintptr_t next=((uintptr_t)m.BaseAddress+m.RegionSize+0xffff)&~(uintptr_t)0xffff;if(next<=cursor)return NULL;cursor=next;
 }
 return NULL;
}
int wmain(int argc,wchar_t **argv){
 if(argc<4 || argc>6)return 2;
 worker_mode=(argc==5 && !wcscmp(argv[4],L"worker")) || (argc==6 && !wcscmp(argv[4],L"worker-endurance"));
 nested_mode=argc==5 && !wcscmp(argv[4],L"nested");
 cost_mode=argc==5 && !wcscmp(argv[4],L"cost");
 allocator_mode=argc==5 && !wcscmp(argv[4],L"allocator");
 normal_only_mode=argc==6 && !wcscmp(argv[4],L"normal-endurance");
 endurance_mode=argc==6 && (!wcscmp(argv[4],L"endurance") || !wcscmp(argv[4],L"worker-endurance") || normal_only_mode);
 if(argc>=5 && !worker_mode && !nested_mode && !cost_mode && !endurance_mode && !allocator_mode)return 2;
 if(endurance_mode){wchar_t *end=NULL;unsigned long seconds=wcstoul(argv[5],&end,10);if(!argv[5][0]||!end||*end||seconds<6||seconds>7200)return 2;endurance_seconds=(unsigned)seconds;}
 DWORD_PTR old_affinity=0;
 if(cost_mode || endurance_mode){
  DWORD_PTR allowed=0,system=0;
  if(!GetProcessAffinityMask(GetCurrentProcess(),&allowed,&system)||!allowed)return 21;
  DWORD_PTR selected=allowed&(~allowed+1);
  old_affinity=SetThreadAffinityMask(GetCurrentThread(),selected);
  if(!old_affinity)return 21;
  cost_affinity=(uint64_t)selected;
 }
 uint32_t source_rva=allocator_mode?0x78b0:worker_mode?0x191700:0xa930,source_size=allocator_mode?961:worker_mode?673:155;
 if(_setmode(_fileno(stdin),_O_BINARY)==-1)return 2;
 SetErrorMode(SEM_FAILCRITICALERRORS|SEM_NOGPFAULTERRORBOX);
 /* Preclaim the original's namespace. Never connect it to an unrelated server. */
 HANDLE pipe=CreateNamedPipeW(L"\\\\.\\pipe\\AntiPessimizerPipe",PIPE_ACCESS_DUPLEX|FILE_FLAG_FIRST_PIPE_INSTANCE|FILE_FLAG_OVERLAPPED,PIPE_TYPE_BYTE|PIPE_READMODE_BYTE|PIPE_WAIT,1,4096,4096,0,NULL);
 if(pipe==INVALID_HANDLE_VALUE)return 3;
 OVERLAPPED connect={0};connect.hEvent=CreateEventW(NULL,TRUE,FALSE,NULL);if(!connect.hEvent)return 3;
 BOOL pending=ConnectNamedPipe(pipe,&connect);if(!pending && GetLastError()!=ERROR_IO_PENDING)return 3;
 HANDLE sender=NULL;
 if(worker_mode){
  /* DLLHandler uses the Delphi heap to log thread notifications. The original
   * DLL uses CreateThread and the observed heap took its unlocked path. Keep
   * the pipe sender alive across all measured calls, with no attach/detach
   * notifications running in parallel with the original or cloned Worker. */
  reference_server=pipe;
  command_ready=CreateEventW(NULL,FALSE,FALSE,NULL);
  command_done=CreateEventW(NULL,FALSE,FALSE,NULL);
  if(!command_ready || !command_done)return 19;
  sender=CreateThread(NULL,0,command_sender,NULL,0,NULL);
  if(!sender || WaitForSingleObject(command_done,5000)!=WAIT_OBJECT_0)return 19;
 }
 HMODULE dll=LoadLibraryW(argv[1]);if(!dll){fprintf(stderr,"LoadLibrary original failed %lu\n",GetLastError());return 4;}
 if(WaitForSingleObject(connect.hEvent,5000)!=WAIT_OBJECT_0)return 5;
 HANDLE worker=(worker_mode||normal_only_mode||allocator_mode)?original_worker((unsigned char *)dll):NULL;
 if((worker_mode||normal_only_mode||allocator_mode) && !worker)return 18;
 DWORD transferred=0;if(!GetOverlappedResult(pipe,&connect,&transferred,FALSE))return 5;CloseHandle(connect.hEvent);
 OVERLAPPED send={0};send.hEvent=CreateEventW(NULL,TRUE,FALSE,NULL);if(!send.hEvent)return 5;
 const uint32_t end_command[2]={4,0};
 BOOL written=WriteFile(pipe,end_command,sizeof(end_command),&transferred,&send);
 if(!written && GetLastError()!=ERROR_IO_PENDING)return 5;
 if(!written && (WaitForSingleObject(send.hEvent,5000)!=WAIT_OBJECT_0 || !GetOverlappedResult(pipe,&send,&transferred,FALSE)))return 5;
 CloseHandle(send.hEvent);if(transferred!=sizeof(end_command))return 5;
 unsigned char *image=(unsigned char *)dll;
 static const unsigned char prefix[]={0x55,0x53,0x48,0x83,0xec,0x38,0x48,0x8b,0xec,0x48,0x89,0x6d,0x28};
 if(!worker_mode && !allocator_mode && memcmp(image+source_rva,prefix,sizeof(prefix)))return 6;
 unsigned char original[4096];memcpy(original,image+source_rva,source_size);
 if(worker_mode||normal_only_mode||allocator_mode){
  if(WaitForSingleObject(worker,5000)!=WAIT_OBJECT_0)return 19;
  CloseHandle(worker);
  /* The reviewed worker stores its owned client handle at this RIP operand. */
  unsigned char *worker_source=image+0x191700;
  if(memcmp(worker_source+0x59,"\x48\x89\x05",3))return 19;
  int32_t displacement=0;memcpy(&displacement,worker_source+0x5c,4);
  reference_client=(HANDLE *)(worker_source+0x60+displacement);
  if(*reference_client==INVALID_HANDLE_VALUE || !CloseHandle(*reference_client))return 19;
  *reference_client=INVALID_HANDLE_VALUE;
  reference_image=(uintptr_t)image;
  measurement_thread=GetCurrentThreadId();
  if(!AddVectoredExceptionHandler(1,reference_typed_exception))return 19;
 }
 if(allocator_mode){
  uintptr_t table[3];memcpy(table,image+0x1a8c78,sizeof(table));
  if(table[0]!=(uintptr_t)(image+0x78b0) || table[1]!=(uintptr_t)(image+0x7c80) || table[2]!=(uintptr_t)(image+0x7ea0))return 26;
  static const unsigned char alloc_prefix[]={0x55,0x57,0x56,0x53,0x48,0x83,0xec,0x28,0x48,0x8b,0xec};
  static const unsigned char free_prefix[]={0x55,0x56,0x53,0x48,0x83,0xec,0x20,0x48,0x8b,0xec};
  if(memcmp(image+0x78b0,alloc_prefix,sizeof(alloc_prefix)) || memcmp(image+0x7c80,free_prefix,sizeof(free_prefix)))return 26;
  memcpy(&reference_free,&table[1],sizeof(reference_free));
 }
 reference_target=(uintptr_t)(image+source_rva);
 fprintf(stderr,"original Delphi: %s\n",allocator_mode?"bounded allocator/free pairs after worker exit":worker_mode?"worker ctEnd and typed EReadError":normal_only_mode?"valid caller-owned constructor only":"valid constructor and nil-object exception");
 if(!pairs(allocator_mode?100:4) || bad || (allocator_mode?caught!=0:worker_mode?typed_exceptions!=4:normal_only_mode?caught!=0:observed_exception!=0x0eedfadeu)){fprintf(stderr,"original baseline failed caught=%ld code=%lx\n",caught,observed_exception);return 7;}
 HMODULE adapter=LoadLibraryW(argv[2]);if(!adapter)return 8;
 union {FARPROC proc;uintptr_t (*address)(void);} helper;helper.proc=GetProcAddress(adapter,"APReferenceUnwindAddress");if(!helper.proc)return 8;
 union {FARPROC proc;BOOL (*validate)(uintptr_t,uintptr_t,uint32_t,const RUNTIME_FUNCTION *,uint32_t,uint32_t);} verifier;
 verifier.proc=GetProcAddress(adapter,allocator_mode?"APReferenceValidateAllocatorPlan":"APReferenceValidatePlan");if(!verifier.proc)return 8;
 union {FARPROC proc;BOOL (*start)(uintptr_t,uint32_t,const wchar_t *);} capture_start;
 capture_start.proc=GetProcAddress(adapter,"APReferenceStartCapture");if(!capture_start.proc)return 8;
 union {FARPROC proc;BOOL (*finish)(uint32_t *,uint32_t *,uint32_t *);} capture_finish;
 capture_finish.proc=GetProcAddress(adapter,"APReferenceFinishCapture");if(!capture_finish.proc)return 8;
 union {FARPROC proc;uintptr_t (*address)(void);} enter_helper,exit_helper;
 enter_helper.proc=GetProcAddress(adapter,"APReferenceEnterAddress");exit_helper.proc=GetProcAddress(adapter,"APReferenceExitAddress");if(!enter_helper.proc || !exit_helper.proc)return 8;
 FILETIME created,exited,kernel,user;
 if(!GetProcessTimes(GetCurrentProcess(),&created,&exited,&kernel,&user))return 8;
 uint64_t created_ticks=((uint64_t)created.dwHighDateTime<<32)|created.dwLowDateTime;
 unsigned char *memory=allocate_near(image);if(!memory)return 9;
 printf("{\"pid\":%lu,\"created\":%llu,\"loaded\":%llu,\"allocation\":%llu,\"enter\":%llu,\"exit\":%llu,\"unwind\":%llu}\n",GetCurrentProcessId(),(unsigned long long)created_ticks,(unsigned long long)(uintptr_t)image,(unsigned long long)(uintptr_t)memory,(unsigned long long)enter_helper.address(),(unsigned long long)exit_helper.address(),(unsigned long long)helper.address());fflush(stdout);
 uint32_t size=0;RUNTIME_FUNCTION functions[3];
 if(fread(&size,4,1,stdin)!=1 || size==0 || size>8192 || fread(functions,sizeof(functions),1,stdin)!=1 || fread(memory,size,1,stdin)!=1)return 10;
 for(unsigned i=0;i<3;i++)if(functions[i].BeginAddress>=functions[i].EndAddress || functions[i].EndAddress>size || functions[i].UnwindData>=size || (i && functions[i].BeginAddress<functions[i-1].EndAddress))return 10;
 if(!verifier.validate((uintptr_t)image,(uintptr_t)memory,size,functions,source_rva,source_size)){fprintf(stderr,"native scope validation failed\n");return 14;}
 if(!allocator_mode){
 unsigned char *info=memory+functions[1].UnwindData;
 uint32_t info_bytes=4+((info[2]+1)&~1)*2;
 unsigned char *descriptor=info+info_bytes+4;
 /* The canonical source runtime entry must never be replaceable by a
  * secondary chained record (or an adjacent unrelated procedure). */
 uint32_t *source_runtime=(uint32_t *)(descriptor+16);
 *source_runtime+=12;
 BOOL wrong_source=verifier.validate((uintptr_t)image,(uintptr_t)memory,size,functions,source_rva,source_size);
 *source_runtime-=12;
 if(wrong_source){fprintf(stderr,"native validator accepted a changed source runtime entry\n");return 14;}
 uint32_t scope_at=0;memcpy(&scope_at,descriptor+52,4);
 uint32_t *landing=(uint32_t *)(descriptor+scope_at+4);
 *landing^=1;
 BOOL corrupt_accepted=verifier.validate((uintptr_t)image,(uintptr_t)memory,size,functions,source_rva,source_size);
 *landing^=1;
 if(corrupt_accepted){fprintf(stderr,"native validator accepted a changed catch destination\n");return 14;}
 if(worker_mode){
  uint32_t scope_bytes=0;memcpy(&scope_bytes,descriptor+40,4);
  unsigned char *block=descriptor+scope_at+scope_bytes;
  for(uint32_t field=0;field<3;field++){
   /* First typed block: header Count, source RVA, bytes, then table Count,
      class-slot RVA and landing RVA. Each must be checked against the source. */
   uint32_t *word=(uint32_t *)(block+(field==0?12:field==1?16:20));
   *word^=1;
   BOOL accepted=verifier.validate((uintptr_t)image,(uintptr_t)memory,size,functions,source_rva,source_size);
   *word^=1;
   if(accepted){fprintf(stderr,"native validator accepted typed metadata corruption %u\n",field);return 14;}
  }
 }
 } else {
  unsigned char *info=memory+functions[1].UnwindData;
  uint32_t n=4+((info[2]+1)&~1)*2;
  info[n+4]^=1;
  BOOL accepted=verifier.validate((uintptr_t)image,(uintptr_t)memory,size,functions,source_rva,source_size);
  info[n+4]^=1;
  if(accepted)return 14;
  info[1]^=1;
  accepted=verifier.validate((uintptr_t)image,(uintptr_t)memory,size,functions,source_rva,source_size);
  info[1]^=1;
  if(accepted)return 14;
 }
 DWORD protection=0;
 if(!VirtualProtect(memory,16384,PAGE_EXECUTE_READ,&protection)||!FlushInstructionCache(GetCurrentProcess(),memory,size)||!RtlAddFunctionTable(functions,3,(DWORD64)(uintptr_t)memory))return 11;
 union {FARPROC proc;BOOL (*flush)(void);} capture_flush;
 capture_flush.proc=GetProcAddress(adapter,"APReferenceFlushCapture");if(!capture_flush.proc)return 16;
 if(!capture_start.start((uintptr_t)image,source_rva,argv[3]))return 16;
 reference_flush=capture_flush.flush;
 reference_target=(uintptr_t)memory;
 fprintf(stderr,"cloned Delphi: %s\n",allocator_mode?"allocator buffers, matching free and Go metrics":worker_mode?"typed Exception catch, normal return and Go metrics":"original handler, capture/resume/reraise and cleanup");
 if(!(endurance_mode?reference_endurance((uintptr_t)(image+source_rva),(uintptr_t)memory):cost_mode?reference_cost((uintptr_t)(image+source_rva),(uintptr_t)memory):pairs(100)) || bad || (allocator_mode?caught!=0:worker_mode?(caught!=0 || typed_exceptions!=(endurance_mode?(LONG)(9+endurance_seconds*30):104)):caught!=(normal_only_mode?0:endurance_mode?(LONG)(9+endurance_seconds*30):cost_mode?209:nested_mode?416:104))){fprintf(stderr,"clone failed caught=%ld code=%lx bad=%ld\n",caught,observed_exception,bad);return 12;}
 if(sender){
  DWORD status=1;
  command_stop=TRUE;
  if(!SetEvent(command_ready) || WaitForSingleObject(sender,5000)!=WAIT_OBJECT_0 ||
     !GetExitCodeThread(sender,&status) || status)return 19;
  CloseHandle(sender);CloseHandle(command_ready);CloseHandle(command_done);
 }
 uint32_t entries=0,returns=0,unwinds=0;
 if(!capture_finish.finish(&entries,&returns,&unwinds) || entries!=(endurance_mode?10u+endurance_seconds*30:cost_mode?210u:nested_mode?800u:200u) || returns!=(endurance_mode?((worker_mode||normal_only_mode||allocator_mode)?10u+endurance_seconds*30:5u+endurance_seconds*15):cost_mode?105u:(worker_mode||allocator_mode)?200u:nested_mode?400u:100u) || unwinds!=(endurance_mode?((worker_mode||normal_only_mode||allocator_mode)?0u:5u+endurance_seconds*15):cost_mode?105u:(worker_mode||allocator_mode)?0u:nested_mode?400u:100u) || (nested_mode && max_nested_depth!=3)){fprintf(stderr,"native capture incomplete enter=%u return=%u unwind=%u\n",entries,returns,unwinds);return 17;}
 if((!worker_mode && !normal_only_mode && !allocator_mode && observed_exception!=0x0eedfadeu) || memcmp(original,image+source_rva,source_size))return 15;
 if(!RtlDeleteFunctionTable(functions)||!VirtualFree(memory,0,MEM_RELEASE))return 13;
 printf("{\"baseline_pairs\":%u,\"instrumented_pairs\":%u,\"entries\":%u,\"returns\":%u,\"unwinds\":%u,\"caught\":%ld,\"exception_code\":%lu,\"typed_exceptions\":%ld,\"nested_filter_depth\":%u",endurance_mode?4u+endurance_seconds*15:cost_mode?104u:allocator_mode?100u:4u,endurance_mode?5u+endurance_seconds*15:cost_mode?105u:100u,entries,returns,unwinds,caught,observed_exception,typed_exceptions,max_nested_depth);
 if(allocator_mode){
  if(allocator_allocations!=400 || allocator_frees!=400)return 27;
  printf(",\"allocator\":{\"allocations\":%llu,\"frees\":%llu,\"requested_bytes\":%llu,\"max_request\":65536,\"sizes\":16}",(unsigned long long)allocator_allocations,(unsigned long long)allocator_frees,(unsigned long long)allocator_bytes);
 }
 if(cost_mode){
  printf(",\"cost\":{\"clock_hz\":%llu,\"affinity_mask\":%llu,\"warmup_pairs\":%u,\"pairs_per_trial\":%u,\"calls_per_pair\":2,\"trials\":[",(unsigned long long)cost_frequency,(unsigned long long)cost_affinity,COST_WARMUP_PAIRS,COST_PAIRS);
  for(unsigned i=0;i<COST_TRIALS;i++)printf("%s{\"baseline_first\":%s,\"baseline_ticks\":%llu,\"instrumented_ticks\":%llu}",i?",":"",cost_trials[i].baseline_first?"true":"false",(unsigned long long)cost_trials[i].baseline_ticks,(unsigned long long)cost_trials[i].instrumented_ticks);
  printf("]}");
 }
 if(endurance_mode){
  printf(",\"endurance\":{\"workload\":\"%s\",\"seconds_per_mode\":%u,\"clock_hz\":%llu,\"affinity_mask\":%llu,\"warmup_pairs\":5,\"calls_per_second\":30,\"adapter_resident_in_baseline\":true,\"modes\":[",worker_mode?"typed-worker":normal_only_mode?"constructor-normal":"constructor",endurance_seconds,(unsigned long long)cost_frequency,(unsigned long long)cost_affinity);
  for(unsigned mode=0;mode<2;mode++){
   printf("%s{\"instrumented\":%s,\"samples\":[",mode?",":"",mode?"true":"false");
   for(unsigned i=0;i<=endurance_seconds;i++){ReferenceResourceSample *sample=&resource_samples[mode][i];
    printf("%s{\"qpc\":%llu,\"calls\":%u,\"call_ticks\":%llu,\"private_bytes\":%llu,\"working_set_bytes\":%llu,\"user_100ns\":%llu,\"kernel_100ns\":%llu,\"handles\":%u}",i?",":"",(unsigned long long)sample->qpc,sample->calls,(unsigned long long)sample->call_ticks,(unsigned long long)sample->private_bytes,(unsigned long long)sample->working_set_bytes,(unsigned long long)sample->user_100ns,(unsigned long long)sample->kernel_100ns,sample->handles);
   }
   printf("]}");free(resource_samples[mode]);
  }
  printf("]}");
 }
 if((cost_mode||endurance_mode) && !SetThreadAffinityMask(GetCurrentThread(),old_affinity))return 21;
 printf("}\n");fflush(stdout);
 /* ExitProcess owns RTL/worker teardown; never unload a DLL underneath its worker. */
 return 0;
}
