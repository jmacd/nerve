CGT ?= /usr/share/ti/cgt-pru
PYUIO ?= /opt/source/py-uio
LINKER = $(PYUIO)/pru-examples/fw-c/am335x.cmd
FLAGS = -v3 -O2 --endian=little --include_path=$(CGT)/include --include_path=../../firmware --include_path=.

FIRMWARE = ../../firmware

verify.out produce.out: mailbox.h timer.h
produce.out: $(FIRMWARE)/rows.h
consume.out: $(FIRMWARE)/slots.cmd
consume.out: QUEUE = $(FIRMWARE)/slots.cmd

verify.out produce.out consume.out: %.out: %.c $(FIRMWARE)/pipeline.h $(LINKER) Makefile
	$(CGT)/bin/clpru $(FLAGS) $< -z -i$(CGT)/lib -o $@ $(LINKER) $(QUEUE) --library=libc.a

uio-stress.out: FLAGS += --define=STRESS
uio-scan.out uio-stress.out: $(FIRMWARE)/scan.c $(FIRMWARE)/pipeline.h timer.h $(FIRMWARE)/slots.cmd $(LINKER) Makefile
	$(CGT)/bin/clpru $(FLAGS) --define=UIO_BLANK --output_file=$(@:.out=.obj) -c $<
	$(CGT)/bin/clpru $(FLAGS) $(@:.out=.obj) -z -i$(CGT)/lib -o $@ $(LINKER) $(FIRMWARE)/slots.cmd --library=libc.a

.PHONY: run pipeline scan stress dark layout purple gradient spirals lab play
run: verify.out
	PYTHONPATH=$(PYUIO)/src python3 -B run.py

pipeline: consume.out produce.out
	PYTHONPATH=$(PYUIO)/src python3 -B run.py pipeline

scan stress: %: uio-%.out produce.out
	PYTHONPATH=$(PYUIO)/src python3 -B run.py $@

dark layout purple gradient spirals lab play: uio-scan.out produce.out
	PYTHONPATH=$(PYUIO)/src python3 -B run.py $@

.DELETE_ON_ERROR:
