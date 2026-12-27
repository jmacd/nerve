CGT ?= /usr/share/ti/cgt-pru
PSSP ?= $(HOME)/pru-software-support-package
LINKER = $(PSSP)/examples/am335x/PRU_Halt/AM335x_PRU.cmd

pins.out: pins.c $(LINKER)
	$(CGT)/bin/clpru -v3 -O2 --endian=little --include_path=$(CGT)/include \
		--include_path=$(PSSP)/include pins.c -z -i$(CGT)/lib \
		--stack_size=0x100 --heap_size=0x100 --warn_sections \
		-o $@ $(LINKER) --library=libc.a

.DELETE_ON_ERROR:
