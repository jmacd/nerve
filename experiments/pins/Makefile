CGT ?= /usr/share/ti/cgt-pru
PSSP ?= $(HOME)/pru-software-support-package
LINKER = $(PSSP)/examples/am335x/PRU_Halt/AM335x_PRU.cmd
FLAGS = -v3 -O2 --endian=little --include_path=$(CGT)/include \
	--include_path=$(PSSP)/include
LINK = -z -i$(CGT)/lib --stack_size=0x100 --heap_size=0x100 --warn_sections

pins.out: pins.c $(LINKER) Makefile
	$(CGT)/bin/clpru $(FLAGS) $< $(LINK) -o $@ $(LINKER) --library=libc.a

# Compile each pulse width as a constant for the PRU delay intrinsic.
WIDTHS = 125 250 500 1000
MODES = pulse fade smooth
IMAGES = $(foreach mode,$(MODES),$(addsuffix .out,$(addprefix $(mode)-,$(WIDTHS))))
IMAGES += pair-250.out

.PHONY: lab
lab: $(IMAGES)

pulse-%.out: MODE = PULSE
fade-%.out: MODE = FADE
smooth-%.out: MODE = SMOOTH
pair-250.out: MODE = PAIR
$(IMAGES): color.c $(LINKER) Makefile
	$(CGT)/bin/clpru $(FLAGS) --define=UNIT_NS=$(lastword $(subst -, ,$(@:.out=))) \
		--define=$(MODE) --output_file=$(@:.out=.obj) -c $<
	$(CGT)/bin/clpru $(FLAGS) $(@:.out=.obj) $(LINK) -o $@ $(LINKER) --library=libc.a

.DELETE_ON_ERROR:
