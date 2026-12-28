CGT ?= /usr/share/ti/cgt-pru
PSSP ?= $(HOME)/pru-software-support-package
EXAMPLE = $(PSSP)/examples/am335x/PRU_RPMsg_Echo_Interrupt1
CC = $(CGT)/bin/clpru
FLAGS = -v3 -O2 --endian=little --include_path=$(CGT)/include \
	--include_path=$(PSSP)/include --include_path=$(EXAMPLE)
LINK = -z -i$(CGT)/lib --stack_size=0x200 --heap_size=0x100 --warn_sections
SCRIPT = $(EXAMPLE)/AM335x_PRU_intc_rscTbl.cmd
SCAN_SCRIPT = $(PSSP)/examples/am335x/PRU_Halt/AM335x_PRU.cmd

SCANNERS = scan.out scan-300.out scan-stress.out scan-stress-300.out
PREPARERS = prepare.out prepare-profile.out prepare-300.out prepare-300-profile.out

.PHONY: all
all: $(SCANNERS) $(PREPARERS)

scan-300.out scan-stress-300.out: FLAGS += --define=REFRESH_HZ=300
scan-stress.out scan-stress-300.out: FLAGS += --define=STRESS
$(SCANNERS): scan.c pipeline.h slots.cmd $(SCAN_SCRIPT) Makefile
	$(CC) $(FLAGS) --output_file=$(@:.out=.obj) -c $<
	$(CC) $(FLAGS) $(@:.out=.obj) $(LINK) -o $@ -m $(@:.out=.map) $(SCAN_SCRIPT) slots.cmd --library=libc.a

prepare-300.out prepare-300-profile.out: FLAGS += --define=MATCH_300
prepare-profile.out prepare-300-profile.out: FLAGS += --define=PROFILE
$(PREPARERS): prepare.c resources.h pipeline.h $(SCRIPT) $(EXAMPLE)/intc_map_1.h Makefile
	$(CC) $(FLAGS) --output_file=$(@:.out=.obj) -c $<
	$(CC) $(FLAGS) $(@:.out=.obj) $(LINK) -o $@ -m $(@:.out=.map) $(SCRIPT) \
		--library=$(PSSP)/lib/rpmsg_lib.lib --library=libc.a

.DELETE_ON_ERROR:
