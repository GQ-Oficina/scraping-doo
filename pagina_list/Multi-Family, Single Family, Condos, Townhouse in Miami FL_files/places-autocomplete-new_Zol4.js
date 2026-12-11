/*
 * PlacesAutocompleteNew — thin wrapper over the Google Places API (New) Autocomplete
 * Data API (AutocompleteSuggestion.fetchAutocompleteSuggestions + Place.fetchFields).
 *
 * Replaces the deprecated google.maps.places.Autocomplete widget (and the jQuery
 * geocomplete plugin) WITHOUT changing page markup: it attaches to an existing
 * <input>, renders its own .pac-container/.pac-item dropdown (styled by
 * places-autocomplete-new.css to match Google's legacy look), and hands the caller
 * a normalized place object shaped like the old address_components consumers expect.
 *
 * Requires the dynamic Maps JS bootstrap loader (google.maps.importLibrary) to be
 * present on the page. No jQuery dependency.
 */
(function (window, document) {
  'use strict';

  var _libsPromise = null;
  function loadLibs() {
    if (!_libsPromise) {
      _libsPromise = (async function () {
        var places = await window.google.maps.importLibrary('places');
        // Geocoder lives in the geocoding library; it powers the free-text find() path.
        var geocoding = await window.google.maps.importLibrary('geocoding');
        return {
          AutocompleteSessionToken: places.AutocompleteSessionToken,
          AutocompleteSuggestion: places.AutocompleteSuggestion,
          Geocoder: geocoding.Geocoder
        };
      })();
    }
    return _libsPromise;
  }

  // Turn a list of {types, long, short} components (+ geometry) into the flat,
  // legacy-compatible shape that ask/sell/valuation each read from.
  function normalize(components, location, formattedAddress, viewport, bounds, locationType) {
    var out = {
      formatted_address: formattedAddress || '',
      location_type: locationType || 'PLACES',
      lat: '',
      lng: '',
      location: '',
      viewport: '',
      bounds: ''
    };

    if (location) {
      var lat = typeof location.lat === 'function' ? location.lat() : location.lat;
      var lng = typeof location.lng === 'function' ? location.lng() : location.lng;
      if (lat != null && lng != null) {
        out.lat = lat;
        out.lng = lng;
        out.location = lat + ',' + lng;
      }
    }
    if (viewport && typeof viewport.toUrlValue === 'function') {
      out.viewport = viewport.toUrlValue();
    }
    if (bounds && typeof bounds.toUrlValue === 'function') {
      out.bounds = bounds.toUrlValue();
    }

    (components || []).forEach(function (c) {
      var key = c.types && c.types[0];
      if (!key) return;
      out[key] = c.long || '';
      out[key + '_short'] = c.short || '';
    });

    return out;
  }

  // New Places API: place.addressComponents -> {types, longText, shortText}
  function componentsFromPlace(place) {
    return (place.addressComponents || []).map(function (c) {
      return { types: c.types, long: c.longText, short: c.shortText };
    });
  }

  // Legacy Geocoder result: address_components -> {types, long_name, short_name}
  function componentsFromGeocode(result) {
    return (result.address_components || []).map(function (c) {
      return { types: c.types, long: c.long_name, short: c.short_name };
    });
  }

  function PlacesAutocomplete(input, opts) {
    this.input = input;
    this.opts = opts || {};
    this.debounceMs = this.opts.debounceMs != null ? this.opts.debounceMs : 200;
    this.minChars = this.opts.minChars != null ? this.opts.minChars : 3;
    this.locationBias = this.opts.locationBias || null;
    this.suggestions = [];
    this.highlight = -1;
    this.token = null;
    this._timer = null;
    this._dropdown = null;
    this._destroyed = false;
    this._init();
  }

  PlacesAutocomplete.prototype._init = function () {
    var self = this;
    this.input.setAttribute('autocomplete', 'off');
    this._onInput = function () { self._scheduleFetch(); };
    this._onKeydown = function (e) { self._onKey(e); };
    this._onBlur = function () { setTimeout(function () { self._closeDropdown(); }, 150); };
    this._onDocClick = function (e) {
      if (e.target !== self.input && self._dropdown && !self._dropdown.contains(e.target)) {
        self._closeDropdown();
      }
    };
    this.input.addEventListener('input', this._onInput);
    this.input.addEventListener('keydown', this._onKeydown);
    this.input.addEventListener('blur', this._onBlur);
    document.addEventListener('click', this._onDocClick);
  };

  PlacesAutocomplete.prototype._newToken = function (libs) {
    this.token = new libs.AutocompleteSessionToken();
  };

  PlacesAutocomplete.prototype._scheduleFetch = function () {
    var self = this;
    if (this._timer) clearTimeout(this._timer);
    this._timer = setTimeout(function () { self._fetch(); }, this.debounceMs);
  };

  PlacesAutocomplete.prototype._fetch = function () {
    var self = this;
    var value = this.input.value.trim();
    if (value.length < this.minChars) { this._closeDropdown(); return; }

    loadLibs().then(function (libs) {
      if (self._destroyed) return;
      if (!self.token) self._newToken(libs);

      var request = { input: value, sessionToken: self.token };
      if (self.opts.includedPrimaryTypes) request.includedPrimaryTypes = self.opts.includedPrimaryTypes;
      if (self.opts.region) request.includedRegionCodes = [].concat(self.opts.region);
      if (self.locationBias) request.locationBias = self.locationBias;

      return libs.AutocompleteSuggestion.fetchAutocompleteSuggestions(request)
        .then(function (res) {
          if (self._destroyed || self.input.value.trim() !== value) return;
          self.suggestions = (res.suggestions || []).filter(function (s) {
            return s.placePrediction;
          });
          self._renderDropdown();
        });
    }).catch(function (err) {
      if (self.opts.onError) self.opts.onError(err);
    });
  };

  function predictionMain(p) {
    if (p.mainText) return p.mainText.toString();
    return p.text ? p.text.toString() : '';
  }
  function predictionSecondary(p) {
    return p.secondaryText ? p.secondaryText.toString() : '';
  }

  PlacesAutocomplete.prototype._renderDropdown = function () {
    var self = this;
    this._closeDropdown();
    if (!this.suggestions.length) return;

    var box = document.createElement('div');
    box.className = 'pac-container pac-logo';
    this.suggestions.forEach(function (s, i) {
      var p = s.placePrediction;
      var item = document.createElement('div');
      item.className = 'pac-item';
      var icon = document.createElement('span');
      icon.className = 'pac-icon pac-icon-marker';
      var query = document.createElement('span');
      query.className = 'pac-item-query';
      query.textContent = predictionMain(p);
      item.appendChild(icon);
      item.appendChild(query);
      var sec = predictionSecondary(p);
      if (sec) {
        item.appendChild(document.createTextNode(' '));
        var secSpan = document.createElement('span');
        secSpan.textContent = sec;
        item.appendChild(secSpan);
      }
      // mousedown (not click) so it fires before the input's blur handler.
      item.addEventListener('mousedown', function (e) {
        e.preventDefault();
        self._select(i);
      });
      item.addEventListener('mouseenter', function () { self._setHighlight(i); });
      box.appendChild(item);
    });

    document.body.appendChild(box);
    this._dropdown = box;
    this.highlight = -1;
    this._position();
  };

  PlacesAutocomplete.prototype._position = function () {
    if (!this._dropdown) return;
    var r = this.input.getBoundingClientRect();
    var scrollY = window.pageYOffset || document.documentElement.scrollTop;
    var scrollX = window.pageXOffset || document.documentElement.scrollLeft;
    this._dropdown.style.left = (r.left + scrollX) + 'px';
    this._dropdown.style.top = (r.bottom + scrollY) + 'px';
    this._dropdown.style.width = r.width + 'px';
  };

  PlacesAutocomplete.prototype._setHighlight = function (i) {
    if (!this._dropdown) return;
    var items = this._dropdown.querySelectorAll('.pac-item');
    if (this.highlight >= 0 && items[this.highlight]) items[this.highlight].classList.remove('pac-item-selected');
    this.highlight = i;
    if (i >= 0 && items[i]) items[i].classList.add('pac-item-selected');
  };

  PlacesAutocomplete.prototype._onKey = function (e) {
    if (!this._dropdown || !this.suggestions.length) return;
    if (e.keyCode === 40) { // down
      e.preventDefault();
      this._setHighlight(Math.min(this.highlight + 1, this.suggestions.length - 1));
    } else if (e.keyCode === 38) { // up
      e.preventDefault();
      this._setHighlight(Math.max(this.highlight - 1, 0));
    } else if (e.keyCode === 13) { // enter -> pick highlighted, else first (legacy parity)
      e.preventDefault();
      if (e.stopImmediatePropagation) e.stopImmediatePropagation();
      this._select(this.highlight >= 0 ? this.highlight : 0);
    } else if (e.keyCode === 27) { // esc
      this._closeDropdown();
    }
  };

  PlacesAutocomplete.prototype._select = function (i) {
    var self = this;
    var s = this.suggestions[i];
    if (!s) return;
    this._closeDropdown();

    loadLibs().then(function (libs) {
      var place = s.placePrediction.toPlace();
      return place.fetchFields({
        fields: ['addressComponents', 'location', 'formattedAddress', 'displayName', 'viewport']
      }).then(function () {
        var normalized = normalize(
          componentsFromPlace(place),
          place.location,
          place.formattedAddress,
          place.viewport,
          null,
          'PLACES'
        );
        self.input.value = place.formattedAddress || predictionMain(s.placePrediction);
        self.token = null; // end the billing session after a selection
        if (self.opts.onSelect) self.opts.onSelect(normalized);
      });
    }).catch(function (err) {
      if (self.opts.onError) self.opts.onError(err);
    });
  };

  PlacesAutocomplete.prototype._closeDropdown = function () {
    if (this._dropdown && this._dropdown.parentNode) {
      this._dropdown.parentNode.removeChild(this._dropdown);
    }
    this._dropdown = null;
    this.highlight = -1;
  };

  // Free-text geocode (no prediction chosen). Used by sell.php update_map()/find()
  // and the ask->sell preset-address handoff. Geocoder is NOT deprecated.
  PlacesAutocomplete.prototype.find = function (text) {
    return loadLibs().then(function (libs) {
      return new Promise(function (resolve) {
        new libs.Geocoder().geocode({ address: text }, function (results, status) {
          if (status === 'OK' && results && results[0]) {
            var r = results[0];
            resolve(normalize(
              componentsFromGeocode(r),
              r.geometry.location,
              r.formatted_address,
              r.geometry.viewport,
              r.geometry.bounds,
              r.geometry.location_type
            ));
          } else {
            resolve(null);
          }
        });
      });
    });
  };

  PlacesAutocomplete.prototype.setLocationBias = function (bias) {
    this.locationBias = bias;
  };

  PlacesAutocomplete.prototype.destroy = function () {
    this._destroyed = true;
    if (this._timer) clearTimeout(this._timer);
    this._closeDropdown();
    this.input.removeEventListener('input', this._onInput);
    this.input.removeEventListener('keydown', this._onKeydown);
    this.input.removeEventListener('blur', this._onBlur);
    document.removeEventListener('click', this._onDocClick);
  };

  window.PlacesAutocompleteNew = {
    attach: function (inputOrId, opts) {
      var input = typeof inputOrId === 'string'
        ? document.getElementById(inputOrId.replace(/^#/, ''))
        : inputOrId;
      if (!input) {
        throw new Error('PlacesAutocompleteNew.attach: input not found: ' + inputOrId);
      }
      return new PlacesAutocomplete(input, opts);
    }
  };
})(window, document);
