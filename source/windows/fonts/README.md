# Dock numerals

`dock-numerals.ttf` is a subset of Open Sans Semibold (`OpenSans-Semibold.ttf`, Debian `fonts-open-sans` 1.11). Digitized data copyright (c) 2010–2011, Google Corporation. Upstream: https://www.opensans.com/ . This subset retains only decimal digits and the percent sign to keep memory and executable size low. The font has been modified by subsetting; its license is Apache 2.0 (see `../licenses/Open-Sans-Apache-2.0.txt`).

Reproduce using fontTools:

```
pyftsubset OpenSans-Semibold.ttf --text='0123456789%' --output-file=dock-numerals.ttf --layout-features='' --name-IDs='0,1,2,6,13,14'
```
