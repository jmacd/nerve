CGT ?= /usr/share/ti/cgt-pru
PYUIO ?= /opt/source/py-uio
LINKER = $(PYUIO)/pru-examples/fw-c/am335x.cmd
FLAGS = -v3 -O2 --endian=little --include_path=$(CGT)/include --include_path=../../firmware

FIRMWARE = ../../firmware

verify.out produce.out: mailbox.h
produce.out: $(FIRMWARE)/rows.h
consume.out: $(FIRMWARE)/slots.cmd
consume.out: QUEUE = $(FIRMWARE)/slots.cmd

verify.out produce.out consume.out: %.out: %.c $(FIRMWARE)/pipeline.h $(LINKER) Makefile
	$(CGT)/bin/clpru $(FLAGS) $< -z -i$(CGT)/lib -o $@ $(LINKER) $(QUEUE) --library=libc.a

.PHONY: run pipeline
run: verify.out
	PYTHONPATH=$(PYUIO)/src python3 -B run.py

pipeline: consume.out produce.out
	PYTHONPATH=$(PYUIO)/src python3 -B run.py pipeline

.DELETE_ON_ERROR:
