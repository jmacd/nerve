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
uio-visible.out: FLAGS += --define=UIO_VISIBLE
uio-scan.out uio-stress.out uio-visible.out: $(FIRMWARE)/scan.c $(FIRMWARE)/pipeline.h timer.h $(FIRMWARE)/slots.cmd $(LINKER) Makefile
	$(CGT)/bin/clpru $(FLAGS) --define=UIO --output_file=$(@:.out=.obj) -c $<
	$(CGT)/bin/clpru $(FLAGS) $(@:.out=.obj) -z -i$(CGT)/lib -o $@ $(LINKER) $(FIRMWARE)/slots.cmd --library=libc.a

ART = layout purple gradient spirals lab play
VISIBLE = $(addprefix visible-,$(ART))
.PHONY: firmware pins run pipeline scan stress dark $(ART) $(VISIBLE)
firmware: verify.out consume.out produce.out uio-scan.out uio-stress.out uio-visible.out

pins:
	python3 -B -c 'from panel_pins import check_pins; check_pins(); print("J1/J2 pins ready")'

run: verify.out
	PYTHONPATH=$(PYUIO)/src python3 -B run.py

pipeline: consume.out produce.out
	PYTHONPATH=$(PYUIO)/src python3 -B run.py pipeline

scan stress: %: uio-%.out produce.out
	PYTHONPATH=$(PYUIO)/src python3 -B run.py $@

dark $(ART): uio-scan.out produce.out
	PYTHONPATH=$(PYUIO)/src python3 -B run.py $@

$(VISIBLE): uio-visible.out produce.out
	PYTHONPATH=$(PYUIO)/src python3 -B run.py $@

.DELETE_ON_ERROR:
