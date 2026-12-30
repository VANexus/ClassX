---- MODULE Variants ----
Variant(tag, val) == [tag |-> tag, value |-> val]
VariantTag(v) == v.tag
VariantGetUnsafe(tag, v) == v.value
====
