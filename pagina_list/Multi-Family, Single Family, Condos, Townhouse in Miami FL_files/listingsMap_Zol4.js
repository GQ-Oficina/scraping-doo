/*
 * custombox: southWest.lat+','+southWest.lng+','+northEast.lat+','+northEast.lng
 */

var listingsMap = (function ($, window, document, undefined) {

    $.polygonCount = 0;
    $.drivetimeCenter = {};
    const domMap = $('#map');
    var mData = domMap.data();
    var polygons = setPolygons();
    var custombox = setCustomBox();
    var pak = getUrlParam('pak');
    const listingSearchForm = $('#listing_search_form');
    var listingQueryStarted = false;

    var sortBy = getUrlParam('sortby')[0];
    if (typeof sortBy !== 'undefined' && 'value' in sortBy) {
        sortBy = sortBy.value;
    } else {
        sortBy = '';
    }

    mData.officeAddress = [mData.office_address, mData.office_city, mData.office_state, mData.office_zip].join(" ");
    (mData.similar === 1) ? (mData.similar) : (mData.similar = 0);
    (mData.showagent === 1) ? (mData.showagent) : (mData.showagent = 0);
    (mData.showagency === 1) ? (mData.showagency) : (mData.showagency = 0);
    (mData.showalerts === 1) ? (mData.showalerts) : (mData.showalerts = 0);
    (mData.alertnumber === 1 || mData.alertnumber === 2) ? (mData.alertnumber) : (mData.alertnumber = 0);
    (mData.drivetime === 1) ? (mData.drivetime) : (mData.drivetime = 0);

    if (mData.init_center && mData.init_center.length) {
        mData.intBnds = L.latLng(mData.init_center[0], mData.init_center[1]);
        mData.intZoom = 10;
    } else if (polygons) {
        mData.intBnds = polygons.layer.getBounds().getCenter();
        mData.intZoom = 10;
    } else if (custombox) {
        mData.intBnds = custombox.layer.getBounds().getCenter();
        mData.intZoom = 10;
    } else {
        mData.officeAddress.kvGeocode(function (coords) {
            mData.intBnds = L.latLng(coords.lat, coords.lng);
            mData.intZoom = 12;
        });
    }

//Mark: Setup Map
    var map = L.map('map', {
        scrollWheelZoom: false,
        minZoom: 2
    });

    var googleLayer = new L.gridLayer.googleMutant({
        type: 'roadmap',
        styles: []
    });

    var drawnItems = new L.FeatureGroup();

    var drawControl = new L.Control.Draw({
        position: 'topleft',
        draw: {
            polygon: {
                allowIntersection: true,
                drawError: {
                    color: '#e1e100',
                    message: '<strong>You can\'t draw that</strong>'
                },
                shapeOptions: {
                    color: '#000',
                    weight: 2
                }
            },
            polyline: false,
            circle: false,
            circlemarker: false,
            rectangle: false,
            marker: false
        }
    });
    L.drawLocal.draw.toolbar.buttons.polygon = 'Draw';

    L.Control.Button = L.Control.extend({

        onAdd: function (map) {
            var container = L.DomUtil.create('div', 'leaflet-bar leaflet-control leaflet-control-clear');

            container.innerHTML = '<i class="fa fa-eraser"></i>';
            container.title = 'Clear';
            container.style.backgroundColor = 'white';
            container.style.width = '48px';
            container.style.height = '40px';
            container.style.padding = '7px 8px 8px 8px';
            container.style.margin = '10px 10px 10px 10px';
            container.style.cursor = 'pointer';

            container.onclick = function () {
                $('#drivetime-buttons').addClass('hidden');
                clearPolygons();
                clearRectangles();
                if ($.polygonCount === 0) {
                    map.addControl(drawControl);
                }
            };

            return container;
        },

        onRemove: function (map) {
            // Nothing to do here
        }
    });

    L.control.clear = function (opts) {
        return new L.Control.Button(opts);
    };

    $.clearBtn = L.control.clear({position: 'topleft'});

    /**
     * Add Drivetime icon to map
     */
    if (mData.drivetime === 1) {

        L.Control.Drivetime = L.Control.extend({

            onAdd: function (map) {
                var container = L.DomUtil.create('div', 'leaflet-bar leaflet-control leaflet-control-drive');
                container.innerHTML = '<i class="fa fa-car"></i>';
                container.title = 'Drive';
                container.style.backgroundColor = 'white';
                container.style.width = '48px';
                container.style.height = '40px';
                container.style.padding = '7px 3px 8px 3px';
                container.style.margin = '30px 10px 0px';
                container.style.cursor = 'pointer';

                container.onclick = function () {

                    map.eachLayer(function (layer) {
                        if (layer instanceof L.Marker) {
                            map.removeLayer(layer);
                        }
                    });

                    clearPolygons();
                    clearRectangles();
                    $('#draw').addClass('hidden');
                    $('#drivetime').removeClass('hidden');
                };
                return container;
            }
        });

        L.control.drivetime = function (opts) {
            return new L.Control.Drivetime(opts);
        };

        L.control.drivetime({position: 'topleft'}).addTo(map);
    }

    map.addLayer(drawnItems);
    map.addLayer(googleLayer);

    //Mark: Map functions
    function search() {

        const params = new URLSearchParams({
            setbounds: '',
            showagent: mData.showagent,
            showagency: mData.showagency,
            similar: mData.similar,
            sortby: sortBy,
            showalerts: mData.showalerts,
            alertnumber: mData.alertnumber
        });
        // Build one "search_request" object for advanced parameters
        const searchRequest = mData.parameters_req;
        // Now append everything in 'searchRequest' under the key "search_request[...]"
        Object.entries(searchRequest).forEach(([key, val]) => {
            if (Array.isArray(val)) {
                // If the value is an array, append each item as search_request[key][]=...
                val.forEach(item => params.append(`search_request[${key}][]`, item));
            } else {
                // Otherwise just append search_request[key]=val
                params.append(`search_request[${key}]`, val);
            }
        });

        jQuery.getJSON(`json.php?${params.toString()}`, function (data) {
            if (data.markers.length) {
                processJson(data.markers, data.listingsTotal);
            } else {
                showOffice();
            }
        });

    }

    function customBox(bounds) {
        jQuery.getJSON('json.php?setbounds=' + bounds + '&showagent=' + mData.showagent + '&showagency=' + mData.showagency + '&similar=' + mData.similar + '&sortby=' + sortBy + '&showalerts=' + mData.showalerts + '&alertnumber=' + mData.alertnumber + '', function (data) {

            (data.markers.length) ? (processJson(data.markers, data.listingsTotal)) : (showOffice());
        });

    }

    function polygon(polygonParams) {
        jQuery.getJSON('json.php?' + polygonParams + '&showagent=' + mData.showagent + '&showagency=' + mData.showagency + '&similar=' + mData.similar + '&sortby=' + sortBy + '&showalerts=' + mData.showalerts + '&alertnumber=' + mData.alertnumber + '',
            function (data) {

                (data.markers.length) ? (processJson(data.markers, data.listingsTotal)) : (showOffice());

            }).success(function (data, textStatus, jqXHR) {
            $('#alert').removeClass('hidden');
        });
    }

    function geoNieghborhood(pak) {
        jQuery.getJSON('json.php?pak=' + pak + '&showagent=' + mData.showagent + '&showagency=' + mData.showagency + '&similar=' + mData.similar + '&sortby=' + sortBy + '&showalerts=' + mData.showalerts + '&alertnumber=' + mData.alertnumber + '', function (data) {

            (data.markers.length) ? (processJson(data.markers, data.listingsTotal)) : (showOffice());
        });
    }

    function processJson(json, listingsTotal = null) {
        var listings = [];
        var schools = [];

        for (let item of json) {

            if ('name' in item) {
                schools.push(item);
            }

            if ('mlsid' in item) {
                listings.push(item);
            }

            if ('polygons' in item) {
                var feature = [
                    {
                        type: "Feature",
                        properties: {},
                        geometry: {
                            type: "Polygon",
                            coordinates: item.polygons
                        }
                    }];

                L.geoJSON(feature, {
                    style: function (feature) {
                        return {
                            color: '#000000',
                            weight: 1
                        };
                    },
                }).addTo(map);
            }
        }

        if (listings.length) {
            addListingsLayer(listings);
            updateResultsCount(listingsTotal || listings.length);
        }
        /**
         * Not Adding the schools layer ATM. don't call this function
         * (schools.length) ? (addSchoolsLayer(schools)) : ('');
         */

    }

    function addSchoolsLayer(schools) {
        var schoolMarkers = [];
         for(let school of schools) {
             
            var icon = L.divIcon({
                html: '<i class="fa fa-graduation-cap" title="' + school.name + '"></i>',
                iconSize: [22, 22],
                iconAnchor: [24, 24],
                popupAnchor: [-20, -22],
                className: 'school-div-icon'
            });

            var content = "<div>";
            content += '<div class="popup-schooldistrict">' + school.district + ' School District</div>';
            content += ' <p class="listpopup">' + school.name + '</p></div>';
            popup = L.popup({
                className: "school-popup",
                maxHeight: 125,
                closeButton: false
            }).setLatLng(L.latLng(school.lat, school.lon)).setContent(content);

            var sMarker = L.marker(L.latLng(school.lat, school.lon), {
                zIndexOffset: -100,
                icon: icon
            }).bindPopup(popup).on('mouseover', function (e) {

                this.openPopup();

            }).on('mouseout', function (e) {

                this.closePopup();

            });
            schoolMarkers.push(sMarker);

        }
        $.schoolsLayer = L.layerGroup(schoolMarkers);
        $.toggle = 1;

    }

    function addListingsLayer(listings) {
        var markers = L.markerClusterGroup({
            maxClusterRadius: 25
        });
        var markersList = [];
        var popup = [];
        var fr_shortPrice = false;

        if (typeof Localize !== 'undefined') {
            if (Localize.getLanguage() === 'fr-CA') {
                fr_shortPrice = true;
            }
        }

        for (let listing of listings) {

            if (listing?.show_map_link === false) {
                // don't render the marker when explicitly set to false
                continue;
            }

            // Check if labelprice is null, undefined, or only contains '$'
            if (!listing.labelprice || listing.labelprice.trim() === '' || listing.labelprice.trim() === '$') {
                listing.labelprice = 'Sold';
            } else if (fr_shortPrice === true) {
                listing.labelprice = listing.labelprice.replace('$', '').replace(',', ' ') + ' $';
            }

            var icon = L.divIcon({
                className: 'kv-leaflet-div-icon kv-map-marker',
                html: listing.labelprice + '<a href="' + listing.linktolisting + '" title="' + listing.address + '"></a>',
                iconSize: [],
                iconAnchor: [32, 8.5]

            });

            var content;

            if ('dont_crop_photos' in listing && listing.dont_crop_photos) {
                listing.dont_crop_photos = 'background-size: contain;';
            }

            var template = $('#pop-up').html();
            var customTags = ['<%', '%>'];
            Mustache.parse(template, customTags);
            content = Mustache.render(template, listing);
            popup = L.popup({className: 'kv-popup'}).setLatLng(L.latLng(listing.lat, listing.lon)).setContent(content);
            
            var marker = L.marker(L.latLng(listing.lat, listing.lon), {
                icon: icon,
                mlsKey: listing.mls + '_' + listing.mlsid  // Store MLS key on marker
            }).bindPopup(popup).on('click', function () {
                this.openPopup();
                popupopen = new Event('popupopen');
                window.dispatchEvent(popupopen);
            });

            markersList.push(marker);
        }

        markers.addLayers(markersList);
        map.addLayer(markers);

        $.hoverZoom = function (event) {
            // Find marker by MLS key
            var marker = markersList.find(m => m.options.mlsKey === event.mark);
            if (marker) {
                markers.zoomToShowLayer(marker, function () {
                    marker.openPopup();
                });
            }
        };

        if (!$.polygonCount) {
            const bounds = markers.getBounds();

            if (bounds.isValid()) {
                map.fitBounds(bounds, {
                    maxZoom: 16,
                    padding: [100, 100] // Simplified padding configuration
                });
            } else {
                showOffice();
            }
        }

        addListingTemplates(listings);
    }

    function addListingTemplates(listings) {

        var contentContainer = $('#map-listings-container');
        var paginationContainer = $('.pagination-container');

        paginationContainer.pagination({
            dataSource: listings,
            pageSize: 24,
            prevText: '<i class="fa fa-angle-left" aria-hidden="true"></i>',
            nextText: '<i class="fa fa-angle-right" aria-hidden="true"></i>',
            callback: function (data, pagination) {

                var template = $('#map_listings').html();
                var customTags = ['<%', '%>'];
                Mustache.parse(template, customTags);
                var output = [];

                for (r = 0; r < data.length; r++) {
                    output.push(Mustache.render(template, data[r]));
                }

                contentContainer.html(output);

                if (contentContainer.data('has_local_logic')) {
                    contentContainer.trigger('reload:lifestyle');
                }

                $('html, body').animate({
                    scrollTop: $('#listings-map').offset().top
                }, 500);

                $('#scrolling-column').animate({
                    scrollTop: 0,
                    opacity: 1
                }, 500);

            }
        });

        var rendered = new Event('map-listings-rendered');
        window.dispatchEvent(rendered)

    }

    function showOffice() {
        var icon = L.divIcon({

            html: '<i class="fa fa-briefcase" title="' + mData.office_name + '"></i>',
            iconSize: [36, 36],
            iconAnchor: [15, 42],
            popupAnchor: [-20, -42],
            className: 'leaflet-div-icon office'

        });

        content = '<a href="contact.php" ><div class="listing-window-image_" style="padding: 12px;">';
        content += '<p class="listpopup_" style="color: black">' + mData.office_name + '<br>';
        content += '' + mData.office_address + ', ' + mData.office_city + ', ' + mData.office_state + ' ' + mData.office_zip + '</p>';
        content += '<p style="color:#999">Sorry there are no listings to display.<br> This is where our office is!</p></div></a>';

        popup = L.popup().setContent(content);

        var marker = L.marker(L.latLng(0, 0), { // Initialize with 0 lat/lng, set when adding to map.

            icon: icon

        }).bindPopup(popup).on('mouseover', function (e) {

            this.openPopup();

        });

        mData.officeAddress.kvGeocode(function (coords) {
            map.setView(L.latLng(coords.lat, coords.lng), 12);
            marker.setLatLng(L.latLng(coords.lat, coords.lng)).addTo(map);
        });

        var contentContainer = $('#map-listings-container');
        contentContainer.prepend(Mustache.render('<div class="box-content">\n' +
            '                     <h6><strong>No matching results</strong></h6>\n' +
            '                      <span>Below are some suggestions to provide you better results.</span>\n' +
            '                      <ul style="margin-top:10px;">\n' +
            '                          <li>\n' +
            '                              <a class="saveSearchButton" href="javascript:void(0);" style="color:#218ac6">\n' +
            '                                  Save this search and notify me when something hits the market\n' +
            '                              </a>\n' +
            '                          </li>\n' +
            '                          <li>\n' +
            '                              <a id="reset-submit" href="javascript:void(0);" style="color:#218ac6">\n' +
            '                                  Remove all filters and search again\n' +
            '                              </a>\n' +
            '                          </li>\n' +
            '                          <li>\n' +
            '                              <a id="reset-open" href="javascript:void(0);" style="color:#218ac6">\n' +
            '                                  Remove all filters\n' +
            '                              </a>\n' +
            '                          </li>\n' +
            '                      </ul>\n' +
            '                  </div>'));
        $('#moreFilters').collapse("show");

        $('#scrolling-column').animate({
            opacity: 1
        }, 500);
    }

//Mark: Map Events

    function startListingQuery() {
        if (listingQueryStarted) {
            return;
        }
        listingQueryStarted = true;

        if (polygons) {
            $("input[name='custombox']").val('');
            $.polygonCount = polygons.points.length;
            var polygonParams = setPolygonUrlParams(polygons.points);
            polygon(polygonParams);

            map.addLayer(polygons.layer);

            if (!$.hasClearBtn) {
                map.addControl($.clearBtn);
            }

            var reqPolygons = polygons.layer.toGeoJSON().geometry.coordinates;

            $.each(reqPolygons, function (index, value) {
                disableLocation();
            });

            map.fitBounds(polygons.layer.getBounds());

        } else if (custombox) {

            map.addLayer(custombox.layer);
            if (!$.hasClearBtn) {
                map.addControl($.clearBtn);
            }
            customBox(custombox.bounds);
            map.fitBounds(custombox.layer.getBounds());

        } else if (pak.length) {
            geoNieghborhood(pak[0].value);
        } else {
            search();
        }
    }

    map.on('load', function (event) {
        startListingQuery();

        $('#loader').removeClass('hidden');
        domMap.css('opacity', .7);

        if ($.polygonCount < 2) {
            map.addControl(drawControl);
        }

        if ($.polygonCount && !$.hasClearBtn) {
            map.addControl($.clearBtn);
        }

    });

    if (!polygons && !custombox && !(pak && pak.length) && typeof mData.intBnds === "undefined") {
        startListingQuery();
    }

    function setPolygons() {

        var vectorLayers = false;
        var polygons = getUrlParam('polygons[]');

        if (polygons.length) {
            vectorLayers = {
                layer: {},
                points: []
            };

            vectorLayers.points = $.map(polygons, function (v, i) {
                return [latLngStringToArray(v.value, true)];
            });

            vectorLayers.layer = L.polygon(vectorLayers.points, {
                color: sessionStorage.getItem('polygon_color') || '#000000',
                weight: sessionStorage.getItem('polygon_border') || 2
            });
            sessionStorage.removeItem('polygon_color')
            sessionStorage.removeItem('polygon_border')

        }

        return vectorLayers;
    }

    function setCustomBox() {

        var vectorLayer = false;
        var custombox = getUrlParam('custombox');

        if (custombox.length && custombox[0].value.length) {

            var bounds = custombox[0].value.replace(/[()+]/g, '');

            vectorLayer = {
                layer: {},
                points: [],
                bounds: bounds
            };
            vectorLayer.points = [latLngStringToArray(bounds)];
            vectorLayer.layer = L.rectangle(vectorLayer.points, {
                color: '#000',
                weight: 2
            });

        }

        return vectorLayer;
    }

    if (typeof mData.intBnds === "undefined") {
        mData.officeAddress.kvGeocode(function (coords) {
            map.setView(L.latLng(coords.lat, coords.lng), 12);
        });
    } else {
        map.setView(mData.intBnds, mData.intZoom);
    }

    map.on('draw:created', function (e) {

        if (!$.hasClearBtn) {
            map.addControl($.clearBtn);
        }

        if (e.layer instanceof L.Polygon) {
            map.addControl($.clearBtn);
            var polygon = e.layer.toGeoJSON().geometry.coordinates;
            addPolygonHiddenField(polygon);
            $('#drivetime').addClass('hidden');
            $('#draw').removeClass('hidden');
            $('#alert').addClass('hidden');

        }

        map.addLayer(e.layer);

        $.polygonCount = $.polygonCount + 1;
        if ($.polygonCount >= 2) {
            map.removeControl(drawControl);
        }

    });
    map.on('draw:drawstart', function () {
        window.IRESendEvent?.('kvc_drawstart.map');

        $('#drivetime').addClass('hidden');
        $('#search-area-link').addClass('hidden')

        //clear area polygons when going into draw mode
        map.eachLayer(function (layer) {
            if (layer instanceof L.GeoJSON) {
                map.removeLayer(layer);
                $('input[name="pak"').remove();
            }
        });
        if (sessionStorage.getItem('search_area_selected')) {
            clearPolygons();
            sessionStorage.removeItem('search_area_selected')
        }
        clearRectangles();
    });

    function addPolygonHiddenField(polygon) {
        $('<input>').attr({
            type: 'hidden',
            name: 'polygons[]',
            value: polygon
        }).appendTo('form#listing_search_form');
        disableLocation();
    }

    $(document).on('ready', function () {
        map.eachLayer(function (layer) {
            if (layer instanceof L.Polygon) {
                disableLocation();
            }
        });
    });

    function disableLocation() {
        let locationTokenfield = $('#location_search-tokenfield')
            .attr('disabled', 'disabled')
            .attr('placeholder', 'Using geographic search mode - click to select location')
            .parents("div:first").css({
                'background-color': '#eee',
                'cursor': 'not-allowed'
            });
        if ($('#location-disabled').length === 0) {
            locationTokenfield.prepend('<div id="location-disabled" style="position:absolute; left:0; right:0; top:0; bottom:0; z-index:1"></div>');
        }
        $('#location_search').removeAttr('data-validation');

    }

    function enableLocation() {
        $('#location_search-tokenfield')
            .removeAttr('disabled')
            .attr('placeholder', 'City, Area, Zip, MLS, or Addr')
            .parents("div:first").css({
            'background-color': '#fff',
            'cursor': 'auto'
        });
        $('#location_search').attr('data-validation', 'required');
    }

    domMap.on('click', '#submit-polygon', function (event) {
        $('input[name="areas[]"]').val('');
        listingSearchForm.submit();
    });

    domMap.on('click', '#cancel-polygon', function (event) {
        clearPolygons();
        $('#draw').addClass('hidden');
        if ($.polygonCount === 0) {
            map.addControl(drawControl);
        }
    });
    // Disable for now.
    $('#map-listings-container').on('click', '.listing-id', function (event) {
        event.preventDefault();
        $.hoverZoom({
            mark: $(this)[0].id
        });
    });

    map.on('layeradd', function () {
        domMap.css('opacity', 1);
        $('#loader').addClass('hidden');
    });

    listingSearchForm.on('click', '#btn-search', function (e) {

        var location = $('#location_search').val();
        var polyFields = [];

        $('input[name^="polygons"]').each(function (i) {
            polyFields.push($(this).val());
        });

        if (!location.length && polyFields.length) {

            $("input[name='custombox']").val('');

        } else if (location.length) {

            clearPolygons();

        }
    });

//Mark: Utilities

    /*
     * Takes a string of comma separated lat/lng coords.
     * type query returns: southWest.lat , southWest.lng , northEast.lat , northEast.lng
     * type custombox returns: L.latLngBounds()
     */
    function setBounds(bounds, type) {
        var box = bounds.split(",");

        if (type === 'custombox') {
            return L.latLngBounds(L.latLng(box[0], box[1]), L.latLng(box[2], box[3]));
        } else if (type === 'query') {
            var bound = box[1] + ',' + box[0] + ',' + box[3] + ',' + box[2];
        }

        return bound;
    }

    function setPolygonUrlParams(polygonPoints) {
        latLng = $.map(polygonPoints, function (v, i) {
            return v.reverse().toString();
        });

        var url = {
            polygons: latLng
        };

        return $.param(url);
    }

    function clearPolygons() {
        $('#location-disabled').remove();
        $('#alert').addClass('hidden');
        $('input[name^="polygons"]').each(function (i) {
            $(this).remove();
        });

        map.eachLayer(function (layer) {
            if (layer instanceof L.Polygon) {
                map.removeLayer(layer);
                map.removeControl($.clearBtn);
                $.hasClearBtn = 0;
            }
        });
        $.polygonCount = 0;
        enableLocation();
    }

    function clearRectangles() {
        $('input[name^="custombox"]').each(function (i) {
            $(this).remove();
        });

        map.eachLayer(function (layer) {
            if (layer instanceof L.Rectangle) {
                map.removeLayer(layer);
                map.removeControl($.clearBtn);
                $.hasClearBtn = 0;
            }
        });
    }

    function toggleSchools() {
        if (!$.toggle) {
            map.removeLayer($.schoolsLayer);
        } else {
            map.addLayer($.schoolsLayer);
        }
        $.toggle = !$.toggle;
    }

    // Places API (New): p.lat/p.lng are plain numbers (legacy geocomplete used LatLng.lat()/lng()).
    PlacesAutocompleteNew.attach('drivetime-address', {
        onSelect: function (p) {
            var lat = typeof p.lat === 'number' ? p.lat : parseFloat(p.lat);
            var lng = typeof p.lng === 'number' ? p.lng : parseFloat(p.lng);

            $.drivetimeCenter = {
                lat: lat,
                lng: lng,
            };

            $('#drivetime').trigger('get-polygon', {
                lat: lat,
                lng: lng,
                duration: $('select[name="duration"]').val()
            });
        }
    });

    $('select[name="duration"]').on('change', function () {

        if (!$.isEmptyObject($.drivetimeCenter)) {
            $('#drivetime').trigger('get-polygon', {
                lat: $.drivetimeCenter.lat,
                lng: $.drivetimeCenter.lng,
                duration: $('select[name="duration"]').val()
            });
        }
    });

    $('#drivetime').on('get-polygon', function (event, data) {

        $.ajax({
            url: location.protocol + '//' + location.host + '/ajax/util.php',
            data: {
                action: 'get_drivetime_polygon',
                duration: data.duration,
                center: data.lat + '|' + data.lng
            },
            dataType: 'json',
            beforeSend: function (jqXHR) {
                $('#loader').removeClass('hidden').html('<span>Calculating Drive Time <i class="fa fa-refresh fa-spin"></i></span>');
                $('#map-col').css('opacity', .7);

                if (localStorage.hasOwnProperty('__' + this.url)) {
                    var cachedData = JSON.parse(localStorage.getItem('__' + this.url));
                    clearPolygons();
                    addPolygonHiddenField(cachedData);
                    this.complete({responseJSON: cachedData}, 'success');
                    return false
                }
            },
            success: function (data) {
                if ($.isEmptyObject(data)) {
                    this.error();
                } else if (typeof (Storage) !== "undefined") {
                    localStorage.setItem('__' + this.url, JSON.stringify(data));
                }
            },
            complete: function (data, textStatus) {
                $('#map-col').css('opacity', 1);
                $('#loader').addClass('hidden');
                if (data.hasOwnProperty('responseJSON') && !$.isEmptyObject(data.responseJSON[0])) {
                    clearPolygons();
                    addPolygonHiddenField(data.responseJSON);
                    $('#drivetime-buttons').removeClass('hidden');
                }
            },
            error: function (jqXHR, textStatus, errorThrown) {
                $('#drivetime-error').removeClass('hidden').html('<span>There was an error, Please try again</span>');
            }
        });

    });

    domMap.on('focus', '#drivetime-address', function () {
        $('#drivetime-error').addClass('hidden');
    });

    $('#submit-drivetime-polygon').on('click', function (event) {
        event.preventDefault();
        $('#loader').removeClass('hidden').html('<span>Searching <i class="fa fa-refresh fa-spin"></i></span>');
        $('#map-col').css('opacity', .7);
        $('input[name="areas[]"]').val('');
        $('input[name="pak"').remove();
        listingSearchForm.submit();
    });

    $('.cancel-drivetime-polygon').on('click', function (event) {
        event.preventDefault();
        clearPolygons();
        $('#drivetime').addClass('hidden');
    });

    /**
     * Alert events
     */
    $('#listings-map').on('click', '#save-alert', function (event) {
        var leadid = $('input[name="leadid"]').val();
        if (leadid > 0) {
            $("#confirm").modal();
        } else {
            $('#save-alert').trigger('alert-login', {
                titleHtml: 'hello title'
            });
        }
    });

    $('#confirm-alert').on('click', function (event) {

        var extra = [];
        var options = [];

        var leadid = $('input[name="leadid"]').val();
        var alertWidth = $('body').width() - Number(($(".container:eq(1)").css('margin-right')).replace("px", "")) * 2;
        var types = $('select[name="types[]"]').val();
        var beds = $('select[name="beds"]').val();
        var baths = $('select[name="baths"]').val();
        var min = $('select[name="min"]').val();
        var max = $('select[name="max"]').val();
        var freq = ($('select[name="freq"]').val()) ? ($('select[name="freq"]').val()) : (2);
        var minfootage = $('select[name="minfootage"]').val();
        var minacres = $('select[name="minacres"]').val();

        options = $('select[name="options[]"]').map(function () {
            return $(this).val();
        }).get();

        if (minfootage !== undefined) {
            extra.push('listings.footage >= ' + minfootage);
        }
        if (minacres !== undefined) {
            extra.push('listings.acreage >= ' + minacres);
        }
        if (options.length > 0) {
            $.each(options, function (i, v) {
                extra.push(v);
            });

        }


        var polygons = $('input[name="polygons[]"]').map(function () {
            return $(this).val();
        }).get();

        var alertData = {
            leadid: leadid,
            types: types,
            areas: [],
            beds: beds,
            baths: baths,
            min: min,
            max: max,
            extrafield: extra,
            polygons: polygons,
            freq: freq
        };

        $.ajax({
            type: "GET",
            url: location.protocol + '//' + location.host + '/ajax.php?action=alert2',
            data: alertData,
            success: function (ret) {
                $('#alert').addClass('hidden');
                $.bootstrapGrowl("Alerts Updated!", {
                    ele: 'body',
                    type: 'success',
                    offset: {
                        from: 'top',
                        amount: 3
                    },
                    align: 'center',
                    width: alertWidth,
                    delay: 6000,
                    allow_dismiss: true,
                    stackup_spacing: 10
                });
            }
        });
    });

    $('#cancel-alert').on('click', function (event) {
        $('#alert').addClass('hidden');
    });

    function updateResultsCount(resultsCount) {
        var formattedCount = parseInt(resultsCount) === 10000 ? '10,000+' : parseInt(resultsCount).toLocaleString();
        $('.map-listing-results-summary')
            .find('p')
            .css({visibility: 'visible'})
            .find('.results-count')
            .text(formattedCount);
    }

    $(window).load(function () {
        $('html, body').animate({
            scrollTop: $('#listings-map').offset().top
        }, 500);
    });

    listingSearchForm.on('click', '#location-disabled', function () {
        clearPolygons()
    })

    listingSearchForm.on('submit', function () {
        $('#loader').removeClass('hidden');
        domMap.css('opacity', .7);
    })

    $.mapMoved = 0;
    map.on('dragend zoomend', function () {
        $.mapMoved++;
        if ($.mapMoved > 1) {
            $('#search-area-link').removeClass('hidden')
        }
    });

    $('#search-area-link').on('click', function () {

        $('.token > .token-label').next('.close').trigger('click');
        $('input[name="areas[]"]').val('');

        sessionStorage.setItem('polygon_color', 'transparent')
        sessionStorage.setItem('polygon_border', 0)
        sessionStorage.setItem('search_area_selected', true)

        clearPolygons();

        const latLngBounds = map.getBounds();
        const center = latLngBounds.getCenter();
        let latLngs = [];

        latLngs.push(latLngBounds.getSouthWest());//bottom left
        latLngs.push({lat: latLngBounds.getSouth(), lng: center.lng});//bottom center
        latLngs.push(latLngBounds.getSouthEast());//bottom right
        latLngs.push({lat: center.lat, lng: latLngBounds.getEast()});// center right
        latLngs.push(latLngBounds.getNorthEast());//top right
        latLngs.push({lat: latLngBounds.getNorth(), lng: map.getCenter().lng});//top center
        latLngs.push(latLngBounds.getNorthWest());//top left
        latLngs.push({lat: map.getCenter().lat, lng: latLngBounds.getWest()});//center left

        var boundaryPolygon = new L.Polygon(latLngs).toGeoJSON().geometry.coordinates;

        addPolygonHiddenField(boundaryPolygon);

        listingSearchForm.submit();

    });

    return map;
}(jQuery, window, document));
