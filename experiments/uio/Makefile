CGT ?= /usr/share/ti/cgt-pru
PYUIO ?= /opt/source/py-uio
LINKER = $(PYUIO)/pru-examples/fw-c/am335x.cmd
FLAGS = -v3 -O2 --endian=little --include_path=$(CGT)/include --include_path=../../firmware

verify.out: verify.c ../../firmware/pipeline.h $(LINKER) Makefile
	$(CGT)/bin/clpru $(FLAGS) $< -z -i$(CGT)/lib -o $@ $(LINKER) --library=libc.a

.PHONY: run
run: verify.out
	PYTHONPATH=$(PYUIO)/src python3 -B run.py

.DELETE_ON_ERROR:
