# memo version numbering

Status: draft. This spec is normative: an implementation that disagrees
with it is wrong. A rule is stated in the indicative. The word "may"
grants a permission. Text labelled Informative states no requirement.
This spec has no version.

This spec specifies how the version of a spec is numbered.

A version is `MAJOR.MINOR`, two decimal numbers without leading zeros.
Corrections to the text that change no meaning don't change the
version number.

Within a major version, a new minor version only widens what is valid.
What was valid keeps its meaning. Any other change needs a new major
version. For example, what is valid under 1.1 is valid under 1.4, with
the same meaning. Each spec defines what the same meaning is for the
things it specifies. Output, where nothing is valid or invalid, states
its own rule for minor versions instead ([output, Versions
1](output.md#versions)).
