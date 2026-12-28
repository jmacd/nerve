CGT ?= /usr/share/ti/cgt-pru
PSSP ?= $(HOME)/pru-software-support-package
EXAMPLE = $(PSSP)/examples/am335x/PRU_RPMsg_Echo_Interrupt1
CC = $(CGT)/bin/clpru
FLAGS = -v3 -O2 --endian=little --include_path=$(CGT)/include \
	--include_path=$(PSSP)/include --include_path=$(EXAMPLE)
LINK = -z -i$(CGT)/lib --stack_size=0x200 --heap_size=0x100 --warn_sections
SCRIPT = $(EXAMPLE)/AM335x_PRU_intc_rscTbl.cmd
SCAN_SCRIPT = $(PSSP)/examples/am335x/PRU_Halt/AM335x_PRU.cmd

.PHONY: all
all: scan.out prepare.out prepare-profile.out

scan.out: scan.c pipeline.h slots.cmd $(SCAN_SCRIPT) Makefile
	$(CC) $(FLAGS) $< $(LINK) -o $@ -m scan.map $(SCAN_SCRIPT) slots.cmd --library=libc.a

prepare-profile.out: FLAGS += --define=PROFILE
prepare.out prepare-profile.out: prepare.c resources.h pipeline.h $(SCRIPT) $(EXAMPLE)/intc_map_1.h Makefile
	$(CC) $(FLAGS) --output_file=$(@:.out=.obj) -c $<
	$(CC) $(FLAGS) $(@:.out=.obj) $(LINK) -o $@ -m $(@:.out=.map) $(SCRIPT) \
		--library=$(PSSP)/lib/rpmsg_lib.lib --library=libc.a

.DELETE_ON_ERROR:
