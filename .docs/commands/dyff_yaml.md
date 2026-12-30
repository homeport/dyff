## dyff yaml

Converts input documents into YAML format

### Synopsis


Converts input document into YAML format while preserving the order of all keys.


```
dyff yaml [flags] <file-location> ...
```

### Options

```
  -p, --plain                           output in plain style without any highlighting
  -r, --restructure                     restructure map keys in reasonable order
  -i, --in-place                        overwrite input file with output of this command
  -O, --omit-indent-helper              omit indent helper lines in highlighted output
      --enforce-document-start-marker   print YAML document start marker even when not necessarily required
  -h, --help                            help for yaml
```

### Options inherited from parent commands

```
  -c, --color                        specify color usage: on, off, or auto (default auto)
  -w, --fixed-width int              disable terminal width detection and use provided fixed value (default -1)
  -k, --preserve-key-order-in-json   use ordered keys during JSON decoding (non standard behavior)
  -t, --truecolor                    specify true color usage: on, off, or auto (default auto)
```

### SEE ALSO

* [dyff](dyff.md)	 - dyff

