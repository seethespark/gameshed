# Bugs

Ids are `GSB` and a number, never reused.

### GSB1 Duck Face: the judge wavers over clumsy ducks
**Status:** todo · **Size:** M · **Found:** development · **For:** person

A small nudge changes the verdict on badly shaken ducks 6.5% of the time (93.51% steady, against the test's own 95% line).
Clear ducks, heaps and other animals all pass. `make test` reports this but doesn't fail on it. **To decide:** retrain the
judge, or accept it, as these ducks sit close to the pass mark anyway.
