$(function () {

    'use strict';

    // Form security: fingerprint and timestamp
    const formRenderTimestamp = Math.floor(Date.now() / 1000);
    let fingerprintPromise = null;

    function getFingerprint() {
        if (!fingerprintPromise && typeof FingerprintJS !== 'undefined') {
            fingerprintPromise = FingerprintJS.load().then(fp => fp.get()).catch(function() {
                return null;
            });
        }
        return fingerprintPromise || Promise.resolve(null);
    }

    /* Checkboxes rendering */
    $('input[type=checkbox]:not(.imagecheck):not(.switch):not(.bee-hamburger-trigger):not(.privacy-checkbox), input[type=radio]').ezMark();

    /* Change view from search pages */
    $("input[name=rtype]").change(function () {

        var $x = $(this);

        if ($("#areahide").children().length > 0) {

            $("#listing_search_form").submit();

        } else { //coming from a map search by custom bounds (draw rectangle); must also remove "advanced" param to prevent zero results; will default to saved alerts results

            var newParam = 'rtype=' + $x.val();
            var paramKey = 'rtype';
            var newHash = "rslt";
            var removeParams = '';

            replaceParamReloadWindow(window, newParam, paramKey, removeParams, newHash);
        }

    });

    $("form.lender_ques_form").submit(function () {

        event.preventDefault();

        const form = this;
        const data = $(form).serialize();

        $.ajax({
            beforeSend: function () {

                $(".lender_ques_form button span").html('<i class="fa fa-refresh fa-spin" style="font-size: 1.05em; margin:0px"></i> &nbsp; &nbsp Sending Your Question...');

            },
            url: ajaxPath,
            data: data,
            method: "POST",
            dataType: 'json',
            success: function (result, textStatus, jqXHR) {
                const statusCode = jqXHR.status;

                if (statusCode === 200) {
                    messageAlert("Your message has been sent!  Someone will contact you shortly.");
                    $(".lender_ques_form button span").html('Ask Another Mortgage Question');
                    form.reset();
                }

            },
            error: function () {
                messageAlert("There was an error, Please try again", 'danger');
            }
        });
    });


    $('#recruit_form').submit(function (event) {

        event.preventDefault();
        const form = this;
        const data = $(form).serialize();

        var ui = {
            btn: $('#send_recruit span'),
            btn_html: $('#send_recruit span').html(),
            btn_sending: '<i class="fa fa-refresh fa-spin"></i>',
            success_message: 'Your message has been sent!  Someone will contact you shortly.',
            email_field: $('#email'),
            phone_field: $('#phone')
        };

        $.ajax({

            beforeSend: function () {

                ui.btn.html(ui.btn_sending);

            },
            url: ajaxPath,
            data: data,
            method: "POST",
            dataType: 'json',

            success: function (result, textStatus, jqXHR) {
                const statusCode = jqXHR.status;

                if (statusCode === 200) {
                    messageAlert(ui.success_message);
                    ui.btn.html(ui.btn_html);
                    ui.email_field.val('');
                    ui.phone_field.val('');

                }
            },
            error: function() {
                messageAlert("There was an error, Please try again", 'danger');
            }
        });
    });


    $("#mf_askques form, #ask-ques-form, #contact_form, #contact_form_msg").submit(function (e) {
        e.preventDefault();
        const form = this;
        const $form = $(form);

        let data = $form.serialize();
        data += '&form_render_timestamp=' + encodeURIComponent(formRenderTimestamp);

        getFingerprint().then(function(result) {
            if (result && result.visitorId) {
                data += '&fingerprint=' + encodeURIComponent(result.visitorId);
            }
        }).finally(function() {
            $.ajax({
                url: ajaxPath,
                data: data,
                method: "POST",
                dataType: 'json',
                button: $form.find(':submit'),
                buttonHtml: '',
                modal: $form.closest('.modal'),
                beforeSend: function () {
                    this.buttonHtml = $(this.button).html();
                    $(this.button).html('Sending <i class="fa fa-refresh fa-spin"></i>').prop('disabled', true);
                },
                success: function (result, textStatus, jqXHR) {
                    const statusCode = jqXHR.status;
                    if (statusCode === 200) {
                        // WEB-1971: fire the site's Conversion Code only after a successful submission
                        if (result && result.post_lead_conversion_html && typeof window.kvApplyPostLeadConversion === 'function') {
                            window.kvApplyPostLeadConversion(result.post_lead_conversion_html);
                        }
                        messageAlert("Your message has been sent! Your agent will contact you shortly.");
                        $(this.button).html(this.buttonHtml).prop('disabled', false);
                        if ($(this.modal)) {
                            $(this.modal).modal('toggle');
                        }
                        form.reset();
                    }
                },
                error: function() {
                    messageAlert("There was an error, Please try again", 'danger');
                    $(this.button).html(this.buttonHtml).prop('disabled', false);
                }
            });
        });
    });


    $.validate({
        form: '#request-showing',
        errorMessageClass: 'text-danger',
        onSuccess: function (form) {
            // Create a hidden input field for the timezone
            $('<input>').attr({
                type: 'hidden',
                name: 'timezone',
                value: Intl.DateTimeFormat().resolvedOptions().timeZone
            }).appendTo(form);

            $.ajax({
                url: ajaxPath,
                data: $(form).serialize(),
                method: 'POST',
                dataType: 'text',
                button: $(form).closest('form').find(':submit'),
                buttonHtml: '',
                beforeSend: function ($form) {
                    this.buttonHtml = $(this.button).html();
                    $(this.button).html('Sending <i class="fa fa-refresh fa-spin"></i>').prop('disabled', true);
                },
                success: function (data, textStatus, jqXHR) {
                    const statusCode = jqXHR.status;

                    if (statusCode === 200) {
                        messageAlert('Your showing request has been sent! Your agent will contact you shortly.');
                        $(this.button).html(this.buttonHtml).prop('disabled', false);
                        $('#mf_reqshow').modal('toggle');
                        form[0].reset();
                    } else {
                        messageAlert('There was an error, Please try again', 'danger');
                        $(this.button).html(this.buttonHtml).prop('disabled', false);
                    }
                },
            });
            return false; // Will stop the submission of the form
        },
    });

    $.validate({
        form : '#testimonial-form',
        errorMessageClass: 'text-danger',
        onSuccess : function(form) {
            $.ajax({
                url: location.protocol + '//' + location.host + '/ajax/util.php',
                data: $(form).serialize(),
                method: "POST",
                dataType: 'text',
                success: function (data, textStatus, jqXHR) {
                    const statusCode = jqXHR.status;

                    if (statusCode === 200) {
                        messageAlert("Thank You!");
                        form[0].reset();
                    }
                },
                error: function() {
                    messageAlert("There was an error, Please try again", 'danger');
                }
            });
            return false;
        }
    });

    /* Require Login Functions */

    function advancedFeaturesLoginModal(data)
    {
        let modalTitle = '';
        if(!$('#login_modal').hasClass('cro')) {
            modalTitle = 'Please register for advanced features...';
        } else {
            modalTitle = '<b>Register for Advanced Features</b>';
        }
        $('#login_modal').modal();
        if('titlehtml' in data) {
            $('.modal-title').html(data.titlehtml);
        } else {
            $('.modal-title').html('<span class="hidden-sm-down">'+modalTitle+'</span><span class="hidden-md-up">For Advanced Features...</span>');
        }

        if (data.hasOwnProperty('action')) {
            if(data.action === 'market_report') {

                $("form.modal-login-form input[name='backto']").val('market-report.php?'+ data.backTo +'#market-report')

            } else { // assumes action == save || similar
                $("form.modal-login-form input[name='mls']").val(data.mls);
                $("form.modal-login-form input[name='mlsid']").val(data.mlsid);
            }
        }
    }

    // AI search button component is now handled by the shared module
    // See: /templates/common/assets/js/ai-search-button.js

    $("#calc_payments_login, #print_flyer_login, #email_alerts_login, #virtual_tour_login").on('click', function (event) {
        event.preventDefault();
        event.stopPropagation();

        advancedFeaturesLoginModal({});

    });

    $('a.ask-question').on('click', function () {

        if ($(this).attr('data-is_logged_in')) {
            $('#mf_askques').modal('show');
        } else {
            advancedFeaturesLoginModal({});
            var store = {
                routingTag: $(this).data('routing_tag') || null,
                routingNote: $(this).data('routing_note') || null
            };
            $(this).trigger('storeLrTag', store);
        }
    });

    $('a.showing-request').on('click', function(){
        if($(this).attr('data-is_logged_in')) {
            $('#mf_reqshow').modal('show');
        } else {
            advancedFeaturesLoginModal({});
            var store = {
                routingTag: $(this).data('routing_tag') || null,
                routingNote: $(this).data('routing_note') || null
            };
            $(this).trigger('storeLrTag', store);
        }
    });

    $('.listing-box-image, .listing-row-image, #map-listings-container, .nav-item').on('click', 'a[data-action="save"], a[data-action="similar"]', function(event){

        event.preventDefault();
        event.stopPropagation();

        var data = event.currentTarget.dataset;

        if(data.leadid && parseInt(data.leadid) !== 0 && data.action ==='save') {
            $.get(ajaxPath, data, function( data ) {
                event.currentTarget.innerText = 'Saved!';
            });
        } else if (data.action ==='similar') {
            window.location.href = '/index.php?similar=1&mls='+data.mls+'&mlsid='+ data.mlsid+ '&rtype=grid#rslt';
        }
        else if((!data.leadid || parseInt(data.leadid) === 0) && (data.action === 'save' || data.action === 'similar')) {
            advancedFeaturesLoginModal(data)
        }

    });
    $('.carousel-link').on('click keypress', function (e) {
        if ('destination' in e.target.dataset && e.target.dataset.destination.length > 0) {
            window.location = e.target.dataset.destination;
        }
    });
    /**
     * Market Report Component
     */
    $('#market-report').on('loginstart', function (event, data) {
        advancedFeaturesLoginModal(data);
    });
    $('#save-alert').on('alert-login', function(event){
        advancedFeaturesLoginModal({});
    });
    $('#comment-login').on('click', function(event){
        advancedFeaturesLoginModal(event.currentTarget.dataset);
    });

    if (location.hash) {
        var target = location.hash;
        if (target === 'market-report') {
            window.scrollTop = document.querySelector(target).offsetTop;
        }

    }

    /*
     * copy the current url to the clipboard
     */
    $(document).on('click', '.copy-url-btn', function (event) {

        var input = document.createElement('input'),
            text = window.location.href;
        document.body.appendChild(input);
        input.value = text;
        input.select();
        document.execCommand('copy');
        document.body.removeChild(input);

        var self = this;
        this.textContent = 'Copied!';

        setTimeout(function () {
            self.textContent = 'Copy Link';
        }, 2000);

    });
    /* Listing Functions */

    $(".listing-box").click(function () {

        if ($(this).attr("data-link") && $(window).width() <= 767) {

            window.location.href = $(this).attr("data-link");

        } else if ($(this).attr("data-link-listing")) {

            window.open($(this).attr("data-link-listing"));

        }
    });
    (function ($, window, document, undefined)
    {
        if ($('#map-town').length) {
            $('#map-town').lazyLoadGoogleMaps({
                callback: function (container, map) {
                    var $container = $(container);

                    var center = null;
                    var dataLat = $container.attr('data-elat');
                    var dataLong = $container.attr('data-elong');

                    if (dataLat && dataLong) {
                        center = new google.maps.LatLng(dataLat, dataLong);
                    }

                    map.setOptions({zoom: 13, center: center, scrollwheel: false, scaleControl: true});

                    var place = String($('#map-town').data().place);

                    var coords = get_coords(place);

                    var townMap = L.map('map-town', {
                        zoom: 12,
                        maxZoom: 20,
                        scrollWheelZoom: false,
                    });

                    var icon = L.divIcon({
                        html: '<i class="fa fa-map-marker" title=""></i>',
                        iconSize: [36, 36],
                        iconAnchor: [36, 36],
                        popupAnchor: [-20, -42],
                    });

                    new L.gridLayer.googleMutant({
                        type: 'roadmap',
                    }).addTo(townMap);

                    if (coords && coords.lat && coords.lng) {
                        townMap.panTo(new L.LatLng(coords.lat, coords.lng));
                        L.marker([coords.lat, coords.lng], {
                            icon: icon,
                        }).addTo(townMap);
                    } else {
                        new google.maps.Geocoder().geocode({address: place}, function (data, status) {
                            console.log({data, status});
                            if (status === google.maps.GeocoderStatus.OK) {
                                var lat = parseFloat(data[0].geometry.location.lat());
                                var lng = parseFloat(data[0].geometry.location.lng());
                                townMap.panTo(new L.LatLng(lat, lng));

                                L.marker([lat, lng], {
                                    icon: icon,
                                }).addTo(townMap);

                                set_coords(place, lat, lng);
                            }
                        });
                    }
                },
            });
        }
    })(jQuery, window, document);


    if ($('#sellmap').length) {
        initSellMap();
    }

    function initSellMap() {

        var coords = document.getElementById('sellmap');

        var lat = parseFloat(coords.dataset.elat.trim());
        var lng = parseFloat(coords.dataset.elong.trim());

        var map = L.map('sellmap', {
            zoom: 16,
            maxZoom: 20,
            center: [(lat) * 1, (lng) * 1]
        });
        var googleLayer = new L.gridLayer.googleMutant({
            type: 'roadmap' // valid values are 'roadmap', 'satellite', 'terrain' and 'hybrid'
        });

        map.addLayer(googleLayer);

        var icon = L.divIcon({
            html: '<i class="fa fa-home" title=""></i>',
            iconSize: [36, 36],
            iconAnchor: [36, 36],
            popupAnchor: [-20, -42]
        });

        map.panTo(new L.LatLng(lat, lng));
        var marker = L.marker([(lat) * 1, (lng) * 1], {
            icon: icon
        }).addTo(map);
    }

    if ($('#loginsellmap').length) {
        initLoginSellMap();
    }

    /* shows map of property after viewed and rerouted to login  */
    function initLoginSellMap() {

        var coords = document.getElementById('loginsellmap');

        var lat = parseFloat(coords.dataset.elat.trim());
        var lng = parseFloat(coords.dataset.elong.trim());

        var map = L.map('loginsellmap', {
            zoom: 16,
            maxZoom: 20,
            center: [(lat) * 1, (lng) * 1]
        });
        var googleLayer = new L.gridLayer.googleMutant({
            type: 'roadmap' // valid values are 'roadmap', 'satellite', 'terrain' and 'hybrid'
        });

        map.addLayer(googleLayer);

        var icon = L.divIcon({
            html: '<i class="fa fa-home" title=""></i>',
            iconSize: [36, 36],
            iconAnchor: [36, 36],
            popupAnchor: [-20, -42]
        });

        map.panTo(new L.LatLng(lat, lng));
        var marker = L.marker([(lat) * 1, (lng) * 1], {
            icon: icon
        }).addTo(map);
    }

    function initContactMap() {

        var address = $("#agency_location_select").val();
        var coords = get_coords(address);

        if (coords && coords.lat && coords.lng) {

            map.panTo(new L.LatLng(coords.lat, coords.lng));

            var icon = L.divIcon({
                html: '<i class="fa fa-briefcase" title=""></i>',
                iconSize: [36, 36],
                iconAnchor: [15, 42],
                popupAnchor: [-20, -42]
            });
            var marker = L.marker([coords.lat, coords.lng], {
                icon: icon
            }).addTo(map);

        } else {

            var geocoder = new google.maps.Geocoder();
            geocoder.geocode({address: address}, function (data, status) {
                if (status === google.maps.GeocoderStatus.OK) {
                    var lat = parseFloat(data[0].geometry.location.lat());
                    var lng = parseFloat(data[0].geometry.location.lng());
                    map.panTo(new L.LatLng(lat, lng));

                    var icon = L.divIcon({
                        html: '<i class="fa fa-briefcase" title=""></i>',
                        iconSize: [36, 36],
                        iconAnchor: [15, 42],
                        popupAnchor: [-20, -42]
                    });

                    var marker = L.marker([lat, lng], {
                        icon: icon
                    }).addTo(map);

                    var address = $("#agency_location_select").val();

                    set_coords(address, lat, lng);

                }

            });
        }
    }

    $("#agency_location_select").change(function () { //contact page; change agency location, changes map

        initContactMap();

    });

    if ($('#map-contact').length) {

        var data = $('#map-contact').data();
        var coords = get_coords(data.address);
        var map = L.map('map-contact', {
            zoom: 15,
            maxZoom: 20,
            scrollWheelZoom: false
        });
        var icon = L.divIcon({
            html: '<i class="fa fa-briefcase" title=""></i>',
            iconSize: [36, 36],
            iconAnchor: [15, 42],
            popupAnchor: [-20, -42]
        });
        new L.gridLayer.googleMutant({
            type: 'roadmap'
        }).addTo(map);

        if (coords && coords.lat && coords.lng) {

            map.panTo(new L.LatLng(coords.lat, coords.lng));

            var marker = L.marker([coords.lat, coords.lng], {
                icon: icon
            }).addTo(map);

        } else {
            new google.maps.Geocoder().geocode({address: data.address}, function (data, status) {
                if (status === google.maps.GeocoderStatus.OK) {
                    var lat = parseFloat(data[0].geometry.location.lat());
                    var lng = parseFloat(data[0].geometry.location.lng());
                    map.panTo(new L.LatLng(lat, lng));

                    var marker = L.marker([lat, lng], {
                        icon: icon
                    }).addTo(map);

                    var address = $('#map-contact').data().address;

                    set_coords(address, lat, lng);

                }

            });
        }
    }

    /* Search Functions */
    $('#listing_search_form, #map-listings-container, #no-listings-box').on('click', '#reset, #reset-submit, #reset-open', function (e) {

        var button = $(this);
        var keywordsField = $('#tokenfield-keywords');
        var locationField = $('#location_search');
        $('.selectpicker').each(function(i, v){
            var defaultVal = (typeof $(v).data('default') !== "undefined") ? $(v).data('default'): '';
            if(!$(v).is('[name="rtype"]')) {
                $(v).selectpicker('val', defaultVal);
            }
        });
        keywordsField .val('');
        locationField.val('');
        $('.tokenfield .token .close').trigger('click');
        $('#areahide :input').each(function (i, v) {
            $(v).remove();
        });

        $('.ez-checkbox', $('#listing_search_form')).each(function(i, v){
           $(v).removeClass('ez-checked');
           $(v).find('input').first().removeAttr('checked');
        });
        $('.imagecheck.trigger', $('#listing_search_form')).each(function(i, v){
            $(v).prop("checked", false);
        });
        $(document).trigger('imagecheck:state');
        button.toggleClass('press');
        setTimeout(function () {
            button.toggleClass('press');
        }, 800);

        if (e.currentTarget.id === 'reset-submit') {
            $("#listing_search_form").submit();
        } else if (e.currentTarget.id === 'reset-open') {
            $('#more-filters-button').trigger('click');
        }
    });

    $("#sortby, #sort-by").change(function () {

        var newParam = $(this).attr("id") + '=' + $(this).val();
        var paramKey = $(this).attr("id");

        replaceParamReloadWindow(window, newParam, paramKey);

    });

    $('#search-actions select[name="sortby"').on('change', function () {

        if (/[?&](advanced=|quick=)/.test(location.search) === false) {
            replaceParamReloadWindow(window, 'sortby=' + $(this).val(), 'sortby');
            return;
        }

        $('form#listing_search_form input[name="sortby"]').val($(this).val());
        $("#listing_search_form").submit();
    });

    $('#search-actions select[name="rtype"]').on('change', function() {

        var rtype = $(this).children('option:selected').val();
        $('form#listing_search_form input[name="rtype"]').val(rtype);

        var href = new URL(window.location);
        href.searchParams.set('rtype', rtype);
        window.location.href = href.toString();

    });



    $("#more-options").click(function (e) {
        window.location = "/index.php?homesearchmore=1#advanced_search_form";
    });

    $('button[data-show_more_search_options=1]').exists(function(){ $(this).trigger("click") });

    $("input[name=rtype]").change(function () {
        $("form#listing_form_search").submit();
    });

    //areas collapse
    $('#more_areas').on('show.bs.collapse', function () {

        $('#show_more').html('Show Less');

    });

    $('#more_areas').on('hide.bs.collapse', function () {

        $('#show_more').html('Show More');

    });

    /* Alerts Functions */
    var addAlertFields = '';
    $('#add_alert').on('click', function() {
        addAlertFields = $('#alertsearch').serialize();
    });

    $('body').on('click', '.saveSearchButton', function() {

        addAlertFields = $('#listing_search_form').serialize();

        if ($('body').data().is_logged_in) {
            $('#search-alert-modal').modal('toggle');
        } else {
            window.saveSearchAfterLogin = true;

            // remove the mls and mlsid from the login modal so it doesn't send a faulty property view here
            $('[name=mls]').val('');
            $('[name=mlsid]').val('');
            $('#login_modal').modal('toggle');
        }
    });

    $('#modal-save-search-btn').on('click', function() {

        // If we don't have any areas selected or a polygon drawn, we need to show an error
        if (!addAlertFields.includes('areas') && !addAlertFields.includes('polygons') && !addAlertFields.includes('pak')) {

            // Hide the modal
            $('#search-alert-modal').modal('toggle');

            // Show error
            $.bootstrapGrowl("Location required", {
                ele: 'body',
                type: 'danger',
                offset: {
                    from: 'bottom',
                    amount: 0
                },
                align: 'center',
                width: $('body').width(),
                delay: 6000,
                allow_dismiss: true,
            }).css({'text-align': 'center'});

            // Return early so we don't attempt to save the alert
            return;
        }

        // Make sure we have the lead id
        if (!addAlertFields?.includes('leadid')) {
            addAlertFields = $('#listing_search_form').serialize();
        }

        $(this).attr('disabled', 'disabled');
        var url = ajaxPath + "?action=addalert";
        $.ajax({
            type: "GET",
            url: url,
            data: addAlertFields + '&' + $('#searchAlertModalForm').serialize(),
            success: function (res) {
                $.bootstrapGrowl("Alert Added!", {
                    ele: 'body',
                    type: 'success',
                    offset: {
                        from: 'bottom',
                        amount: 0
                    },
                    align: 'center',
                    width: $('body').width(),
                    delay: 6000,
                    allow_dismiss: true,
                }).css(
                    {
                        'text-align': 'center'
                    });
                location.reload();
                addAlertFields = '';
            },
            complete: function() {
                $(this).removeAttr('disabled');
            }
        });
    });

    var currentlyDeleting = { leadid: '', alertNumber: ''};
    $('.delete-saved-search').on('click', function() {

        var savedSearchLeadId = $(this).attr('data-leadid');
        var savedSearchTableNumber = $(this).attr('data-number');

        // This will prevent multiple requests being sent for clicking the same delete button
        if (currentlyDeleting.leadid == savedSearchLeadId && currentlyDeleting.alertNumber == savedSearchTableNumber) {
            console.log('already deleting');
            return;
        }

        currentlyDeleting.leadid = savedSearchLeadId;
        currentlyDeleting.alertNumber = savedSearchTableNumber;

        $.ajax({
            type: 'GET',
            url: ajaxPath + '?action=alertremove&leadid=' + savedSearchLeadId + '&tablenumber=' + savedSearchTableNumber,
            success: function(res) {
                $.bootstrapGrowl("Alert Removed", {
                    ele: 'body',
                    type: 'success',
                    offset: {
                        from: 'bottom',
                        amount: 0
                    },
                    align: 'center',
                    width: $('body').width(),
                    delay: 6000,
                    allow_dismiss: true,
                }).css(
                    {
                        'text-align': 'center'
                    });

                location.reload();
            }
        })
    });

    $("#update_alerts").click(function () {

        event.preventDefault();
        var url = ajaxPath + "?action=alert2"; // the script where you handle the form input.
        $.ajax({
            type: "GET",
            url: url,
            data: $("#alertsearch").serialize(),
            success: function (ret) {
                $.bootstrapGrowl("Alerts Updated!", {
                    ele: 'body',
                    type: 'success',
                    offset: {
                        from: 'bottom',
                        amount: 0
                    },
                    align: 'center',
                    width: $('body').width(),
                    delay: 6000,
                    allow_dismiss: true,
                }).css(
                    {
                        'text-align': 'center'
                    });
            }
        });
    });

    if ($('.alert-actions').length && $('.alert-actions').data('unsubscribe')) {
        messageAlert("Sorry to see you go!<br>You are unsubscribed from any emails, phone calls or text messages from our system.");
    }

    $(".alerts").on("change", function (event) {

        checkForAlerts();

    });

    //this one fires only on manage listing alerts page load
    $("#testalert").on("click", function (event) {

        checkForAlerts();

    });

    //on listing alerts form page load fire checkForAlerts
    if ($("#alerttxt").length) {

        $("#testalert").trigger("click");

    }


    $(".cont-email-row #leademail").bind("focus", function () {

        $('#modal-register-btn').removeClass("hidden");

    });

    if(!$('#login_modal').hasClass('cro')) {

        $(".cont-email-row #leademail").bind("keyup change onblur", function () {

        var x = $(this).val();
        if (x.indexOf("@") >= 0) {

            $('.cont-phone-row').removeClass("hidden");
                $('#modal-register-btn').removeClass("hidden");

            }
        });
    }



    /**
     * Carousel Functions
     */
    var details_carousel = $('.gallery');

    details_carousel.on('initialized.owl.carousel', function(event) {
        $('.owl-placeholder').remove();
    });

    details_carousel.owlCarousel({
        lazyLoad: true,
        items: 1,
        nav: true,
        dots: false,
        showThumbs: details_carousel.data('show_thumbs'),
        navText: ['<i class="fa fa-chevron-left"></i>', '<i class="fa fa-chevron-right"></i>']
    }).on("changed.owl.carousel", sync);

    var thumbs = $('#owl-thumbs');

    thumbs.on("initialized.owl.carousel", function () {
        $('.owl-thumbs-placeholder').remove();
        thumbs.find(".owl-item").eq(0).addClass("current");
    }).owlCarousel({
        items: 6,
        dots: false,
        nav: true,
        lazyLoad: true,
        navText: [
            '<i class="fa fa-chevron-left" aria-hidden="true"></i>',
            '<i class="fa fa-chevron-right" aria-hidden="true"></i>'
        ],
        smartSpeed: 200,
        slideSpeed: 500,
        slideBy: 6,
        responsiveRefreshRate: 100
    }).on("changed.owl.carousel");

    thumbs.on("click", ".owl-item", function (e) {
        e.preventDefault();
        var number = $(this).index();
        details_carousel.data("owl.carousel").to(number, 100, true);
    });

    if (thumbs) {
        $(document.documentElement).keyup(function (event) {
            if (event.keyCode === 37) {
                thumbs.trigger('prev.owl.carousel', [100]);
            } else if (event.keyCode === 39) {
                thumbs.trigger('next.owl.carousel', [100]);
            }
        });
    }

    function sync(el) {

        if (!el.relatedTarget.options.showThumbs) {
            return false;
        }

        var current = el.item.index;

        thumbs
            .find(".owl-item")
            .removeClass("current")
            .eq(current)
            .addClass("current");

        var onscreen = thumbs.find(".owl-item.active").length - 1;
        var start = thumbs
            .find(".owl-item.active")
            .first()
            .index();

        var end = thumbs
            .find(".owl-item.active")
            .last()
            .index();

        if (current > end) {
            thumbs.data("owl.carousel").to(current, 100, true);
        }
        if (current < start) {
            thumbs.data("owl.carousel").to(current - onscreen, 100, true);
        }
    }

    $('.listing-carousel').owlCarousel({
        items: 4,
        margin: 30,
        nav: true,
        dots: false,
        lazyLoad: true,
        lazyLoadEager: 1,
        navText: ['<i aria-label="previous" class="fa fa-chevron-left"></i>', '<i aria-label="next" class="fa fa-chevron-right"></i>'],
        responsive: {0: {items: 1}, 540: {items: 2}, 766: {items: 2}, 990: {items: 3}, 1200: {items: 4}}
    });

    var uniqueViews = [];
    /**
     * If prompt_resubscribe is true show the resubscribe overlay
     */
    details_carousel.on('changed.owl.carousel', function (event) {

        if ($(this).data('prompt_resubscribe')) {
            var overlay = $('.owl-resubscribe-overlay');
            overlay.removeClass('hidden');
            details_carousel.trigger('stop.owl.autoplay');
            if (uniqueViews.length === 0 && !overlay.hasClass('hidden')) {
                overlay.addClass('hidden');
            }
        }
    });

    /**
     * show the login modal after show_reg_on_image_view: x number of images
     */
    details_carousel.on('changed.owl.carousel', function (event) {

        if (!uniqueViews.includes(event.item.index)) {
            uniqueViews.push(event.item.index);
        }

        if (uniqueViews.length === $(this).data('show_reg_on_image_view')) {

            $(this).trigger('stop.owl.autoplay');

            setTimeout(function () {

                var loginModal = $("#login_modal").modal();

            }, 700);
        }
    });

    // AI search button modal handling is now managed by the shared module
    // See: /templates/common/assets/js/ai-search-button.js

    // Initialize AI search button after all functions are defined
    if (typeof AISearchButton !== 'undefined') {
        AISearchButton.init({
            loginModalFunction: advancedFeaturesLoginModal
        });
    }

    $("#login_modal").on('hidden.bs.modal', function () {
        if (details_carousel.attr('data-force_lead_registration') === '1') {
            window.location = $(details_carousel).data('return_url');
        }
    });

    (function ($, window, document, undefined) {

        var mfpOwl = {

             maxViews: details_carousel.data('show_reg_on_image_view') || -1,
             forceRegistration: details_carousel.attr('data-force_lead_registration') || 0,
             promptResubscribe: details_carousel.data('prompt_resubscribe') || 0,

            unsetMaxViews: function(){
                details_carousel.data('show_reg_on_image_view', -1);
                return this.maxViews = -1;
            },
            shouldShowReg: function(uniqueViews) {
                return uniqueViews.length === this.maxViews
            },
            shouldShowResub: function(uniqueViews) {
                return (this.promptResubscribe) && (uniqueViews.length > 1)
            },
            syncCarousel: function(slide, speed) {
                details_carousel.trigger('to.owl.carousel', [slide, speed]);
            },
            lockPopup: function() {
                 details_carousel.css({'pointer-events':'none'});
            },
            hideCarousel: function () {
                 details_carousel.parent()
                     .find('.listing-details-label')
                     .css({opacity: 0});
                details_carousel.css({opacity: 0});
                if(thumbs) {
                    thumbs.css({opacity: 0});
                }
            },
            showCarousel: function () {
                details_carousel.parent()
                    .find('.listing-details-label')
                    .css({opacity: 1});
                details_carousel.css({opacity: 1});
                if(thumbs) {
                    thumbs.css({opacity: 1});
                }
            },
            stopCarousel: function() {
                details_carousel.trigger('stop.owl.autoplay');
            }
        };

        $.extend(true, $.magnificPopup.proto, mfpOwl);

    })(jQuery, window, document);

    $(details_carousel).magnificPopup({
        delegate: '.gallery-item',
        type: 'image',
        mainClass: 'mfp-with-zoom',
        fixedContentPos: false,
        gallery: {
            enabled: true
        },
        zoom: {
            enabled: true,
            duration: 300,
            easing: 'ease-in-out',
            opener: function (element) {
                return element;
            }
        },
        image: {
            markup: '<div class="mfp-figure">'+
                '<div class="mfp-close"></div>'+
                '<div class="mfp-img"></div>'+
                '<div class="mfp-bottom-bar">'+
                '<div class="mfp-title"></div>'+
                '<div class="mfp-counter"></div>'+
                '<div class="mfp-label"></div>'+
                '</div>'+ '</div>'

        },
        callbacks: {
            open: function () {
                this.hideCarousel();
                this.stopCarousel();
            },
            markupParse: function(template, values, item) {
                if(item.el[0].dataset.label) {
                    template.children().find('.mfp-label').html(item.el[0].dataset.label);
                }
            },
            close: function () {
                this.showCarousel();
            },
            change: function () {
                this.syncCarousel(this.index, 0);

                if (!uniqueViews.includes(this.index)) {
                    uniqueViews.push(this.index);
                }

                if (this.shouldShowReg(uniqueViews) || this.shouldShowResub(uniqueViews)) {

                    (!this.forceRegistration) ? (this.unsetMaxViews()) : (this.lockPopup());

                    setTimeout(function () {
                        $.magnificPopup.instance.close();
                    }, 200);

                }
            }
        }
    });
    /**
     *  Keep the rest of the handlers from being executed
     *  when resubscribe btn is clicked.
     */
    $('.owl-resubscribe-overlay').on('click', '.btn', function (e) {
        e.stopImmediatePropagation();
    });
    //end carousel functions owl-resubscribe-overlay

    /**
     * Signup selector registration prompt
     */
    $('#login_modal').exists(function (e) {
        var data = $(this).data();
        if('prompt_registration' in data && data.prompt_registration) {


            // show the login modal
            $(this).modal();

            if ($(this).attr('data-force_lead_registration')) {

                // when hidden, go pack to return url only if we are forcing registration
                $(this).modal().on('hidden.bs.modal', function (event) {

                    if ('return_url' in data) {
                        window.location = data.return_url;
                    }

                }).on('shown.bs.modal', () => {
                    if(window.IREGATracking) {
                        window.IRESendEvent?.('registration_modal_shown')
                    }
                })
            }
        }
    });

    /* TYPEAHEAD functions */
   var typeaheadInput = $('.location_search_tahead');
   var tokenLimit = (typeaheadInput.data('use_area_polygons')) ? (1) : (0);
   var tokenfield = $(typeaheadInput).tokenfield({
        limit: tokenLimit,
        typeahead: [{
                minLength: 0,
                highlight: true,
                hint: false
            }, {
                source: searchWithDefaults,
                limit: 50,
                displayKey: 'text',

                templates: {
                    suggestion: function (areas) {

                        var stateString =  (areas.state || false) ? ' ('+ areas.state +')' : '';

                        switch (true) {
                            case 'listing' === areas.key.toLowerCase() :
                                areas.icon = '<i class="fa fa-home" aria-hidden="true"></i>';
                                areas.key = areas.desc;
                                areas.desc = areas.city+", "+areas.state;
                                break;
                            case areas.key.toLowerCase().includes('school') :
                                areas.icon = '<i class="fa fa-graduation-cap" aria-hidden="true"></i>';
                                break;
                            case 'county'=== areas.key.toLowerCase() :
                                areas.icon = '<i class="fa fa-map-marker" aria-hidden="true"></i>';
                                areas.text = areas.text + stateString;
                                break;
                            case 'city' === areas.key.toLowerCase() :
                                areas.icon = '<i class="fa fa-map-marker" aria-hidden="true"></i>';
                                areas.text = areas.text + stateString;
                                break;
                            case 'area' === areas.key.toLowerCase() :
                                areas.icon = '<i class="fa fa-map-marker" aria-hidden="true"></i>';
                                areas.text = areas.text + stateString;
                                break;
                            default:
                                areas.icon = '<i class="fa fa-map-marker" aria-hidden="true"></i>';
                                areas.text = areas.text + stateString;
                        }

                        return '<div class="container">\n' +
                            '    <div class="row">\n' +
                            '        <div class="col-xs-2 icon">'+ areas.icon +'</div>\n' +
                            '        <div class="col-xs-10 info">\n' +
                            '            <div class="col-xs-12 text '+ areas.key +'">'+ areas.text +'</div>\n' +
                            '            <div class="col-xs-6 desc">'+ areas.desc +'</div>\n' +
                            '            <div class="col-xs-6 key">'+ areas.key +'</div>\n' +
                            '        </div>\n' +
                            '    </div>\n' +
                            '</div>';
                    },
                    empty: [
                        '<div class="listings-search-empty-message">',
                        'Unable To find any listings<br>that match this query',
                        '</div>'
                    ].join('\n')
                }
            }],
        createTokensOnBlur: true
    }).on('tokenfield:createtoken', function (event) {
        var existingTokens = $(this).tokenfield('getTokens');
        var custombox = $("input[name='custombox']");
        var hiddenInput;
        var value = ((event.attrs || {}).value || '');
        var label = ((event.attrs || {}).label || '');
        var area_key = ((event.attrs || {}).key || '');
        var state = ((event.attrs || {}).state || '');
        var pak = ((event.attrs || {}).pak || '');
        var total = ((event.attrs || {}).total || '');
        var id = ((event.attrs || {}).id || value
            .replace(/[^a-zA-Z0-9\s]/g, "")
            .replace(/county/gi, "")
            .split(' ')
            .filter(function (el) {

                return !!el;

            }).join('-').toLowerCase());

        var areaHide = $("#areahide");
        var statusesHide = $('#statuseshide');
        var preventDefault = false;

       $.each(existingTokens, function (index, token) {

           var tokenLabel = token.label;

           if (tokenLabel.replace(/county\s/gi, '') === label) {
               preventDefault = true;
           }

       });

       if(preventDefault) {
           event.preventDefault();
           return;
       }

       if (custombox.length) {//clear the custombox input when an area is selected.
           $(custombox).val('');
       }

        //If the search term is a 5 digit num assume it's a zip
        var regex = /^[0-9]{5}?$/;
        if(id.match(regex)) {
            area_key = 'zip';
        }
        if(area_key && area_key === 'School District') {
            area_key = area_key.split(' ').join('_');
        }

        if ($(this).attr("id") == "location_search") {
            $('#location_search-tokenfield').attr('placeholder', '');
            if (area_key == 'multi') {
                $("#areahide").html(`<input type="hidden" name="multi_area_search" id="${id}" value="${value.replace('%', '')}">`);
                $('input[name="display"]').val(value);//set the value when submitting the form programmatically
                $("#listing_search_form").submit();
            } else if (area_key == 'Listing') {
                window.location.href = value;
            } else if (!area_key) {
                $("#areahide").html(`<input type="hidden" name="area_keyword" id="${id}" value="${value}">`);
            } else {

                if (pak) {
                    $(areaHide).append(`<input type="hidden" name="pak" value="${pak}">`);
                    if (statusesHide.length) {
                        $(statusesHide).append(`<input type="hidden" name="statuses[]" value="0">`);
                        $(statusesHide).append(`<input type="hidden" name="statuses[]" value="57">`);
                    }
                } else {
                    if (state) {
                        hiddenInput = `<input type="hidden" name="areas[]" id="${id}" value="${area_key.toLowerCase()}:${value.toLowerCase()}:${state.toLowerCase()}" data-properties="${total}"/>`;
                    } else {
                        hiddenInput = `<input type="hidden" name="areas[]" id="${id}" value="${area_key.toLowerCase()}:${value.toLowerCase()}" data-properties="${total}"/>`;
                    }
                }

                $(areaHide).append(hiddenInput);
                if ($(window).width() < 768) {
                    $('input[name="display"]').val(value);//set the value when submitting the form programmatically
                    $("#listing_search_form").submit();
                }
            }
        } else if ($(this).attr("id") == "quick_header_search") {

            if (pak) {
                $('#areahide2').append(`<input type="hidden" name="pak" value="${pak}">`);
                if (statusesHide.length) {
                    $(statusesHide).append(`<input type="hidden" name="statuses[]" value="0">`);
                    $(statusesHide).append(`<input type="hidden" name="statuses[]" value="57">`);
                }
            }

            $('#quick_header_search-tokenfield').attr('placeholder', '');
            $("#location_search").remove(); //remove advanced search input name=display if on advanced search page and they search from header
            if (area_key == 'multi') {
                $("#areahide2").html(`<input type="hidden" name="mutli_area_search" id="${id}" value="${value.replace('%', '')}">`);
            } else if (!area_key) {
                $("#areahide2").html("<input type='hidden' name='area_keyword' id='" + id + "' value='" + value + "'>");
            } else if (area_key == 'Listing') {
                window.location.href = value;
                return;
            } else {
                if(state) {
                    hiddenInput = `<input type="hidden" name="areas[]" id="${id}" value="${area_key.toLowerCase()}:${value.toLowerCase()}:${state.toLowerCase()}" data-properties="${total}"/>`;
                } else {
                    hiddenInput = `<input type="hidden" name="areas[]" id="${id}" value="${area_key.toLowerCase()}:${value.toLowerCase()}" data-properties="${total}"/>`;
                }
                $("#areahide2").append(hiddenInput);
            }
            // ---- Sync advanced Statuses into header form before submission ----
            (function () {
                var $headerForm = $('form#header-search');
                if (!$headerForm.length) { return; }

                // Map existing statuses already in the header form (e.g., 0 and 57)
                var existing = {};
                $headerForm.find('input[name="statuses[]"]').each(function () {
                    existing[$(this).val()] = true;
                });

                // Read statuses selected in the advanced filter dropdown
                var selectedStatuses = $('#status-selector').val() || [];

                // Append only the missing ones to the header form as hidden inputs
                selectedStatuses.forEach(function (val) {
                    if (!existing[val]) {
                        $('<input>', { type: 'hidden', name: 'statuses[]', value: val }).appendTo($headerForm);
                    }
                });
            }());
            // ---- end sync ----


            $("#header-search").submit();
        }

    }).on('tokenfield:removetoken', function (event) {

       var id = ((event.attrs || {}).id || event.attrs.value
           .replace(/[^a-zA-Z0-9\s-]/g, "").replace(/county/gi, "")
           .split(' ')
           .filter(function (el) {

           return !!el;

       }).join('-').toLowerCase());

       $("#areahide input#" + id).remove();
       $("#areahide input[name='pak']").remove();
       $("#statuseshide input[name='statuses[]'").remove();
    });

    //  Dont allow search to be done until prefetch is loaded
    $('.location_search_tahead').tokenfield('disable');
    var location_search_tahead_promise = listingAreaSearchEngine.initialize();
    location_search_tahead_promise.done(function () {
        $('.location_search_tahead').tokenfield('enable');
    });

    if(typeof tokenfield.data('bs.tokenfield') !== typeof undefined && window.outerWidth <= 767) {

        tokenfield.data('bs.tokenfield').$input.on('typeahead:open', function (event) {

                $('.tt-open').css({
                    height: '250px',
                    'max-width': $('#scrollable-dropdown-menu').width()
                });

                $('.btn-primary').css({
                    position: 'relative',
                    top: '80px',
                    'z-index': '100'
                });

        });

        tokenfield.data('bs.tokenfield').$input.on('typeahead:close', function (event) {
            $('.btn-primary').css({
                position: '',
                top: '',
                'z-index': ''
            });
        });
    }

    if(typeof $('#listing_search_form .location_search_tahead').data('bs.tokenfield') !== typeof undefined) {
        $('#listing_search_form .location_search_tahead').data('bs.tokenfield').$input
            .on('typeahead:asyncsent', function () {
                $(this).closest('.form-control').addClass('typeahead-spinner');
            })
            .on('typeahead:asynccancel typeahead:asyncreceive', function () {
                $(this).closest('.form-control').removeClass('typeahead-spinner');
            }).on('typeahead:select', function(ev, suggestion){
                if(tokenfield.tokenfield().data('bs.tokenfield').options.limit === 1) {
                    $(this).closest('.tokenfield.form-control').children('.token').children('.close').trigger('click');
                    $(this).tokenfield('setTokens', suggestion);
            }
        });
    }
}); // end of document loaded $(function(){})

/**
 * Google Analytics (GA4) Functions
 */

/**
 * Listing search form:
 * Send search form data for homepage,
 * map, list, and grid.
 */
(function () {
    $("#listing_search_form").on('submit', function(event) {
        let formDataString = $(this).serialize();
        let formValues = Object.fromEntries(new URLSearchParams(formDataString));

        let formInput = new Map([
            ['search_query', formValues.display],
            ['beds', formValues.beds],
            ['baths', formValues.baths],
            ['min', formValues.min],
            ['max', formValues.max],
            ['minfootage', formValues.minfootage],
            ['maxfootage', formValues.maxfootage],
            ['minacres', formValues.minacres],
            ['maxacres', formValues.maxacres],
            ['yearbuilt', formValues.yearbuilt],
            ['maxyearbuilt', formValues.maxyearbuilt],
        ]);

        let rtype = $('#search-actions select[name="rtype"]').children('option:selected').val();
        if (!rtype) {
            rtype = 'homepage';

            // types served dropdown
            let typesServed = [];
            $('#types-selector').find("option:selected").each(function(){
               typesServed.push($(this).context.innerText);
            });
            formInput.set('types_served', typesServed);
        }

        if (['map', 'list', 'grid'].includes(rtype)) {
            // types served icons and dropdown
            let typesServed = [];
            $('.types-row input[name="types[]"]').each(function(i, el){
                if (el.checked === true) {
                    typesServed.push(el.id);
                }
            });
            $('.types-row select[name="types[]"]').find("option:selected").each(function(){
                typesServed.push($(this).context.innerText);
            });
            formInput.set('types_served', typesServed);

            // style selections dropdown
            let styleSelections = [];
            $('#style-selector').find("option:selected").each(function(){
                styleSelections.push($(this).context.innerText);
            });
            formInput.set('style_selections', styleSelections);

            // status selections dropdown
            let statusSelections = [];
            $('#status-selector').find("option:selected").each(function(){
                statusSelections.push($(this).context.innerText);
            });
            formInput.set('status_selections', statusSelections);

            // sold filter checkbox
            let soldSelector = $('#sold-filter input[name="sold"]').is(':checked');
            formInput.set('sold_selector', soldSelector);

            // walkscore dropdown
            $('#walkscore-selector').find("option:selected").each(function(){
                if ($(this).context.innerText !== '') {
                    formInput.set('walkscore', $(this).context.innerText);
                }
            });

            // amenities checkboxes
            let amenities = [];
            $('.amenities-checkboxes input[name="options[]"]').each(function(i, el){
                if (el.checked === true) {
                    amenities.push(el.id);
                }
            });
            formInput.set('amenities-checkboxes', amenities);
        }
        var formInputData = Object.fromEntries(formInput);

        window.IRESendEvent?.('listing_search_form.' + rtype, formInputData);
    });
}());

/**
 * Saved search alert form:
 * Send saved search alert form data to GA.
 * Users must be logged in to access this form.
 */
(function () {
    $("#add_alert").on('click', function(event) {
        let alertSearch = $("#alertsearch");

        let formDataString = alertSearch.serialize();
        let formValues = Object.fromEntries(new URLSearchParams(formDataString));

        let formInput = new Map([
            ['search_query', formValues.display],
            ['beds', formValues.beds],
            ['baths', formValues.baths],
            ['min', formValues.min],
            ['max', formValues.max],
        ]);

        // types served dropdown
        let typesServed = [];
        $('#types-selector').find("option:selected").each(function(){
            typesServed.push($(this).context.innerText);
        });
        formInput.set('types_served', typesServed);

        // min sqft dropdown
        $('#min-sqft-selector').find("option:selected").each(function(){
            if ($(this).context.innerText !== '') {
                formInput.set('min_sqft', $(this).context.innerText);
            }
        });

        // max sqft dropdown
        $('#max-sqft-selector').find("option:selected").each(function(){
            if ($(this).context.innerText !== '') {
                formInput.set('max_sqft', $(this).context.innerText);
            }
        });

        // min acres dropdown
        $('#min-acres-selector').find("option:selected").each(function(){
            if ($(this).context.innerText !== '') {
                formInput.set('min_acres', $(this).context.innerText);
            }
        });

        // max acres dropdown
        $('#max-acres-selector').find("option:selected").each(function(){
            if ($(this).context.innerText !== '') {
                formInput.set('max_acres', $(this).context.innerText);
            }
        });

        // options selected dropdown
        let optionsSelected = [];
        $('#options-selector').find("option:selected").each(function(){
            optionsSelected.push($(this).context.innerText);
        });
        formInput.set('options_selected', optionsSelected);

        var formInputData = Object.fromEntries(formInput);

        window.IRESendEvent?.('alertsearch.logged_in', formInputData);
    });
}());

/**
 * Listing cards:
 * Send listing card click event
 * to GA when on mobile.
 */
(function () {
    $(".listing-box, .card, .listing-grid-cell").on('click', function(event) {
        let isMobile = /iPhone|iPad|iPod|Android/i.test(navigator.userAgent);

        if (isMobile) {
            window.IRESendEvent?.('listing_card.mobile');
        }
    });
}());

/*
 ** Listing Functions
 */


function checkForAlerts() {

    var temper = $("#alerttxt").html();
    var url = ajaxPath; // the script where you handle the form input.

    $.ajax({
        type: "GET",
        url: url,
        data: $("#alertsearch").serialize(), // serializes the form's elements.
        success: function (ret) {
            if (ret === '' || !$.isNumeric(ret)) {
                ret = 0;
            }
            num = ret;
            if (ret > 10) {
                ret = '<p ><strong>We found ' + num + ' new properties this week</strong> - The settings for this alert are reasonable.</p>';
                $(".found-listing-alerts-bar").css("width", "90%");
                $(".found-listing-alerts").text(num);
            } else if (ret > 5) {
                ret = '<p ><strong>We found ' + num + ' new properties this week</strong> - The settings for this alert may want to be expanded.</p>';
                $(".found-listing-alerts-bar").css("width", "50%");
                $(".found-listing-alerts").text(num);
            } else {
                ret = '<p ><strong>We found ' + num + ' new properties this week</strong> - The settings for this alert should be expanded.</p>';
                $(".found-listing-alerts-bar").css("width", "10%");
                $(".found-listing-alerts").text(num);
            }

            if (ret != temper) {
                $("#alerttxt").fadeOut('slow').html(ret).fadeIn('slow');

            }
        }
    });
}


//function to uppercase words with spaces removed
function toPascalCase(str) {

    var arr = str.split(/\s|_/);
    for (var i = 0, l = arr.length; i < l; i++) {
        arr[i] = arr[i].substr(0, 1).toUpperCase() +
                (arr[i].length > 1 ? arr[i].substr(1).toLowerCase() : "");
    }
    return arr.join("");

}


var listingAreaSearchEngine = new Bloodhound({

    prefetch: {
        url: ajaxPath + '?action=universal2&searchloc=short',
        transform: function (response) {

            return $.map(response, function (area) {

                area.label = [
                    area.text,
                    area.state
                ].filter(function (el) {

                    return el != null;

                }).join(' ');

                area.id = [
                    area.value,
                    area.state
                ].filter(function (el) {

                    return el != null;

                }).join('-').replace(/\s/g, '-').toLowerCase();

                return area;
            });
        },
        thumbprint: ($('.location_search_tahead').data('use_area_polygons')) ? ('API') : ('LOCAL')
    },
    remote: {
        url: ajaxPath + '?action=universal&searchloc=short&query=%QUERY&return_multi=1&return_mlsid=1',

        prepare: function (query, settings) {

            var CAZip = /[ABCEGHJKLMNPRSTVXY][0-9][ABCEGHJKLMNPRSTVWXYZ][\s]/i;

            if (query.match(CAZip)) {

                query = query.replace(' ', '');

            }
            settings.url = settings.url.replace('%QUERY', query);

            return settings;
        },

        transform: function (response) {

            return $.map(response, function (area) {

                area.label = [
                    area.text,
                    area.state
                ].filter(function (el) {

                    return el != null;

                }).join(' ');

                area.id = [
                    area.value,
                    area.state
                ].filter(function (el) {

                    return el != null;

                }).join('-').replace(/\s/g, '-').toLowerCase();

                return area;
            });
        }
    },
    identify: function (obj) {

        return [
            obj.key,
            obj.value,
            obj.state
        ].filter(function (el) {

            return el != null;

        }).join('-');
    },
    sufficient: 20,
    datumTokenizer: function (d) {
        return Bloodhound.tokenizers.whitespace(d.value);
    },
    queryTokenizer: Bloodhound.tokenizers.whitespace

});



function searchWithDefaults(q, sync, async) {

    if (!q || q === '') {
        sync(listingAreaSearchEngine.index.all());
    } else {
        listingAreaSearchEngine.search(q, sync, async);
    }

}


/* Lead Functions */


function messageAlert(msg, type) {

    type = type || "success";
    var alertWidth = $('body').width() - Number(($(".container:eq(1)").css('margin-right')).replace("px", "")) * 2 || $('body').width();

    $.bootstrapGrowl("<div class='container' style='text-align: left !important'>" + msg + "</div>", {
        ele: 'body', // which element to append to
        type: type, // (null, 'info', 'error', 'success', SDU  also 'myclass' then style "alert-myclass')
        offset: {
            from: 'top',
            amount: 3
        }, // 'top', or 'bottom'
        align: 'center', // ('left', 'right', or 'center')
        width: alertWidth, // (integer, or 'auto')
        delay: 6000,
        allow_dismiss: true,
        stackup_spacing: 10 // spacing between consecutively stacked growls.
    });

}
/**
 * Show login form if lead scrolls more than 1000px
 * If lead opts out of registration
 * Set sessionStorage.loggin_opt_out = 1
 */
(function () {

    if ($('a[name="rslt"]').length) {
        var data = $('body').data();
        var login = $("#login_modal");

        if (!data.is_logged_in && data.login_scroll && login.length) {

            $(window).on('scroll', function () {
                var scrollTop = $(window).scrollTop();
                var elementOffset = $('a[name="rslt"]').offset().top;
                distance = (elementOffset - scrollTop);
                if (distance <= -1000 && !sessionStorage.loggin_opt_out) {
                    login.modal().on('hidden.bs.modal', function () {
                        sessionStorage.loggin_opt_out = 1;
                    });
                }
            });
        }
    }
}());


/**
 * If PPC variable is set, scroll to listing results (thumbs)
 * Set sessionStorage.ppc_scroll = 1 so this behavior does not
 * repeat if the user comes back to the page using the back button
 */
(function () {
    var listings = $('#listing_results_section');
    if (listings.length && listings.data('is_ppc') && !sessionStorage.ppc_scroll) {
        window.location.hash = 'rslt';
        sessionStorage.ppc_scroll = 1;
    }
}());

/**
 * If PPC variable is set on mobile, scroll to listing results (thumbs)
 * Set sessionStorage.ppc_scroll = 1 so this behavior does not
 * repeat if the user comes back to the page using the back button
 */
(function () {
    const isMobile = /iPhone|iPad|iPod|Android/i.test(navigator.userAgent);
    if (isMobile) {
        const listingGrid = document.getElementById('listing-grid-rows');

        if (listingGrid) {
            const searchActions = document.getElementById('search-actions');

            if (searchActions) {
                const searchActionsRect = searchActions.getBoundingClientRect();
                const headerRect = document.getElementById('header').getBoundingClientRect();
                const listingGridParentRect = document.getElementsByClassName('inner-main-content')[0].getBoundingClientRect();

                // distance from top of listing grid to top of viewport
                const listingGridTop = listingGrid.getBoundingClientRect().top;

                const searchActionsHeight = searchActionsRect.bottom - searchActionsRect.top;
                const headerHeight = headerRect.bottom - headerRect.top;
                const paddingHeight = listingGridTop - listingGridParentRect.top;

                // remaining distance scrolls past results-count and offsets searchActions, and padding/lifestyle
                const scrollDistance = listingGridTop - headerHeight - paddingHeight - searchActionsHeight;

                if (searchActions && searchActions.dataset.is_ppc.length && listingGrid && !sessionStorage.ppc_scroll) {
                    window.scroll({
                        top: scrollDistance,
                        left: 0,
                        behavior: "smooth",
                    });
                    sessionStorage.ppc_scroll = 1;
                }
            }
        }
    }
}());

$('#advertise-form').submit(function (event) {
    event.preventDefault();
    var data = $(this).serialize();
    var ui = {
        btn: $('#send-advertise span'),
        btn_html: $('#send-advertise span').html(),
        btn_sending: '<i class="fa fa-refresh fa-spin"></i>',
        success_message: 'Your message has been sent!  Someone will contact you shortly.',
        email_field: $('#email'),
        phone_field: $('#phone'),
        message_field: $('#question')
    };

    $.ajax({

        beforeSend: function () {

            ui.btn.html(ui.btn_sending);

        },
        url: ajaxPath,
        data: data,
        method: "POST",

        success: function (result) {

            if (result === 'sent') {

                messageAlert(ui.success_message);
                ui.btn.html(ui.btn_html);
                ui.email_field.val('');
                ui.phone_field.val('');
                ui.message_field.val('I may want to advertise with you:');

            }
        }
    });
});

/**
 * Popular Options:
 * populate the keyword input field
 * with selected values from the
 * popular options dropdowns.
 */
(function () {
    $('[id^="popular-options-select-"]').on('changed.bs.select', function (event, clickedIndex, newValue, oldValue) {

        const options = $('option', this);
        const isMultiSelect = event.target.multiple;
        /**
         * When this select is not a multiselect:
         * allow only one selection from this set of options
         * to go in the keyword input for the query
         */
        if(!isMultiSelect) {
            var optionValues = options.map(function() {
                return $(this).val(); // Get the value of each option
            }).get();

            $('.token').each(function () {
                $(this).text().slice(0, -1)
                if (optionValues.includes($(this).text().slice(0, -1))) {

                    $(this).remove();
                }
            });
        }

        if (newValue) {

            $('#tokenfield-keywords').tokenfield('createToken', options[clickedIndex].value);

        } else if (oldValue) {

            $('.token').each(function () {

                if ($(this).text().slice(0, -1) === options[clickedIndex].value) {

                    $(this).remove();
                }
            });
        }
    });
    /**
     * Unselect the value from the dropdown
     * when the token is removed from the keywords input
     */
    $('#tokenfield-keywords').on('tokenfield:removedtoken', function (event) {

        $('.popular-options .selectpicker option:selected:not(.bs-title-option)').each(function () {

            if ($(this).val() === event.attrs.value) {

                $(this).prop('selected', false);
                $('.selectpicker').selectpicker('render');

            }
        });
    });
}());
/**
 * Adjust the backgroundphoto_opacity on pages with hero image
 */
(function () {
    var opacity = $('.cover-overlay').data('opacity');
    $('.cover-overlay').css({
        opacity: (opacity >= 0) ? (opacity) : (.8)
    });
}());
/**
 * Send a text message with
 * the CMA Report download link
 */
(function () {
    $('#smscma').on('click', function (event) {
        event.preventDefault();
        var data = $(this).data();
        var button = $(this);
        var params = {
            action: 'smscma',
            cma_url: data.cma_url
        };
        $.ajax({
            beforeSend: function () {
                button.html('<i class="fa fa-refresh fa-spin" style="font-size: 1.05em; margin:0px"></i>');
            },
            url: ajaxPath,
            method: "POST",
            dataType: 'json',
            data: params,
            success: function (response) {
                if (response.success == true) {
                    button.html('Text Sent');
                    messageAlert('Text Message Sent To: ' + response.to);
                } else if (response.success == false) {
                    button.html('Error');
                    messageAlert('There Was An Error. Please Try Again')
                }
            }
        });
    });
}());
/**
 * Send an email message with
 * the CMA Report download link
 */
(function () {
    $('#mailcma').on('click', function (event) {
        event.preventDefault();
        var data = $(this).data();
        var button = $(this);
        var params = {
            action: 'mailcma',
            cma_address: data.cma_address,
            cma_url: data.cma_url,
            agent_name: data.agent_name,
            agent_email: data.agent_email
        };
        $.ajax({
            beforeSend: function () {
                button.html('<i class="fa fa-refresh fa-spin" style="font-size: 1.05em; margin:0px"></i>');
            },
            url: ajaxPath,
            method: "POST",
            data: params,
            dataType: 'json',
            success: function (response) {
                if (response.success == true) {
                    button.html('Email Sent');
                    messageAlert('Email Sent To: ' + response.to);
                } else if (response.success == false) {
                    button.html('Error');
                    messageAlert('There was an error, Please try again.');
                }
            }
        });
    });
}());

/**
 * Add rental prices.
 * Prepend rental prices to the min/max dropdowns
 * when 'Rentals' is selected from the types dropdown.
 * Remove the rental prices when 'Rentals' is unselected.
 */
(function () {
    const typeSelector = $('select[name="types[]"]');
    if (!typeSelector.length) return;

    typeSelector.on('loaded.bs.select changed.bs.select', function (event) {
        if (typeof integerArray !== 'function' || typeof toCurrency !== 'function') {
            console.error('integerArray or toCurrency is not defined');
            return;
        }

        var listingtypes = ['Com Lease', 'Res Lease', 'Lease', 'Land Lease', 'Leasehold', 'Rentals', 'Season Rental'];
        var prices = integerArray(250, 15000);
        var menuState = $(this).data('menuState');
        var selectedValues = [];

        $('option:selected', this).each(function (i, sel) {
            selectedValues.push($.trim($(sel).text()));
        });

        var $minSelect = $('select[name="min"]');
        var $maxSelect = $('select[name="max"]');
        if (!$minSelect.length || !$maxSelect.length) return;

        if (selectedValues.some(function(x) { return listingtypes.includes(x) && menuState !== 1 })) {
            $.each(prices, function (index, value) {
                $minSelect.find('option').eq(1).after($('<option></option>', {value: value, text: toCurrency(value)}));
                $maxSelect.find('option').eq(1).after($('<option></option>', {value: value, text: toCurrency(value)}));
            });
            $(this).data('menuState', 1);
        } else if (selectedValues.some(function(x) { return !listingtypes.includes(x) })) {
            $.each(prices, function (index, value) {
                $minSelect.find('option[value=' + value + ']').remove();
                $maxSelect.find('option[value=' + value + ']').remove();
            });
            $(this).data('menuState', 0);
        }

        $minSelect.selectpicker('refresh');
        $maxSelect.selectpicker('refresh');
    });

    typeSelector.selectpicker();
    typeSelector.trigger('loaded.bs.select');
}());

/**
 * integerArray:
 * Generates an array of integers.
 * @param {type} min
 * @param {type} max
 * @returns {Array|integerArray.prices}
 */
function integerArray(min, max) {
    var prices = [];
    for (i = max; i > 0; i = i - min) {
        prices.push(i);
    }

    return prices;
}
/**
 * toCurrency:
 * Transform an int to currency string.
 * e.g. $12,000
 * @param {type} int
 * @returns {String}
 */
function toCurrency(int) {
    return '$' + int.toString().replace(/,/g, "").replace(/\B(?=(\d{3})+(?!\d))/g, ",");
}

/**
 * runs validation on input fields with .required-email class
 * disables the form button until email is valid.
 * @returns bool
 */
(function () {
    var validateEmail = function (email) {
        var regex = /^([a-zA-Z0-9_.+-])+\@(([a-zA-Z0-9-])+\.)+([a-zA-Z0-9]{2,4})+$/;
        return regex.test(email);
    };
    $('.required-email').on('keyup', function () {
        var valid = validateEmail($(this).val());
        if (!valid) {
            $(this).css('color', 'red');
            $(this).closest('form').find('.btn').attr("disabled", true);

        } else {
            $(this).css('color', '#000');
            $(this).closest('form').find('.btn').attr("disabled", false);

        }
    });

    /**
     * Landing page map
     */
    if ($('#landing-map').length) {

        var officesMap = L.map('landing-map', {
            scrollWheelZoom: false,
            zoom: 10,
            maxZoom: 20,
            zoomControl: false

        });
        var feature_group = L.featureGroup().addTo(officesMap);
        var num_addresses = $('.office_address_for_map').length;
        var geo_coords = [];
        var icon = L.divIcon({
            html: '<i class="fa fa-briefcase" title=""></i>',
            iconSize: [36, 36],
            iconAnchor: [15, 42],
            popupAnchor: [-20, -42]
        });
        new L.gridLayer.googleMutant({
            type: 'roadmap'
        }).addTo(officesMap);

        $('.office_address_for_map').each(function (event) {

            var address = $(this).val();
            var coords = get_coords(address);
            var popup_content = $(this).next('.popup').html();

            if (coords && coords.lat && coords.lng) {
                officesMap.panTo(new L.LatLng(coords.lat, coords.lng));

                var marker = L.marker([coords.lat, coords.lng], {
                    icon: icon
                }).addTo(officesMap).addTo(feature_group);

                marker.bindPopup(popup_content);
                marker.on('mouseover', function (e) {
                    this.openPopup();
                });

                var bounds = officesMap.getBounds();
                if (num_addresses > 1) {
                    officesMap.fitBounds(feature_group.getBounds(), {padding: [30, 30]});
                }
                officesMap.on('popupclose', function () {
                    if (num_addresses > 1) {
                        officesMap.fitBounds(feature_group.getBounds(), {padding: [30, 30]});
                    } else {
                        officesMap.fitBounds(bounds);
                    }
                });

            } else {

                new google.maps.Geocoder().geocode({address: address}, function (data, status) {
                    var lat = parseFloat(data[0].geometry.location.lat());
                    var lng = parseFloat(data[0].geometry.location.lng());
                    officesMap.panTo(new L.LatLng(lat, lng));

                    var marker = L.marker([lat, lng], {
                        icon: icon
                    }).addTo(officesMap).addTo(feature_group);

                    marker.bindPopup(popup_content);
                    marker.on('mouseover', function (e) {
                        this.openPopup();
                    });

                    geo_coords.push([lat, lng]);

                    if (num_addresses === geo_coords.length && num_addresses > 1) {// all addresses are geocoded

                        officesMap.fitBounds(feature_group.getBounds(), {padding: [30, 30]});
                    }

                    var bounds = officesMap.getBounds();
                    officesMap.on('popupclose', function () {
                        if (num_addresses > 1) {
                            officesMap.fitBounds(feature_group.getBounds(), {padding: [30, 30]});
                        } else {
                            officesMap.fitBounds(bounds);
                        }
                    });
                    if (status === google.maps.GeocoderStatus.OK) {
                        set_coords(address, lat, lng);

                    }

                });
            }
        });
    }
}());


/**
 * toggle collapse for MLS disclaimer
 * in footer.mustache
 */
(function () {
    $('body').on('show.bs.collapse', '.collapse.disclaimer', function () {
        var toggle_text = $(this).next('.toggle-text');

        $(this).css({display: 'inline'});
        toggle_text.text('Show Less');

        $(this).on('hide.bs.collapse', function () {
            $(this).css({display: 'none'});
            toggle_text.text('Show More');
        });
    });
}());

function set_coords(address, lat, lng) {

    var key = address.replace(',', '').toLowerCase().trim().split(/\s+/).join('_');
    $.post(location.protocol + '//' + location.host + '/ajax/util.php', {action: 'cache_coords', coords_key: key, lat: lat, lng: lng});

}
function get_coords(address) {

    var key = address.replace(',', '').toLowerCase().trim().split(/\s+/).join('_');
    coords = null;
    $.ajax({
        url: location.protocol + '//' + location.host + '/ajax/util.php',
        type: 'get',
        data: {action: 'get_coords', coords_key: key},
        async: false,
        success: function (data) {
            coords = $.parseJSON(data);
        }
    });
    return coords;
}

/**
 * pickadate Date/Time picker
 */
(function () {
    var dt = new Date();
    var thisHour = dt.getHours();
    var datepicker = $('#date').pickadate({
        container: '#outlet',
        clear: '',
        format: 'dddd mmmm dd, yyyy',
        min: (thisHour >= 23) ? (1) : (true),
        onSet: function (item) {
            var thisMonth = dt.getMonth();
            var thisDate = dt.getDate();
            if ('select' in item) {
                var select = datepicker.get('select');
                setTimeout(timepicker.open, 0);
                if (select.month === thisMonth && select.date === thisDate) {
                    timepicker.set({
                        min: true
                    });
                } else {
                    timepicker.set({
                        min: [6, 00]
                    });
                }
            }
        }
    }).pickadate('picker');

    var timepicker = $('#time').pickatime({
        container: '#outlet',
        max: [23, 00],
        clear: '',
        formatSubmit: 'h:i A',
        onRender: function () {
            $('<button class="btn btn-primary m-t-1 center-block">back to date</button>').
                    on('click', function () {
                        timepicker.close();
                        datepicker.open();
                    }).prependTo(this.$root.find('.picker__box'));
        },
        onSet: function (item) {
            if ('select' in item)
                setTimeout(function () {
                    $datetime.
                            off('focus').
                            val(datepicker.get() + '  ' + timepicker.get()).
                            focus().
                            on('focus', datepicker.open);
                }, 0);
        }
    }).pickatime('picker');

    if (datepicker) {

        var $datetime = $('#request-showing-date').on('click', function (event) {
            if (datepicker.get('open')) {
                datepicker.close();
            }
            else {
                datepicker.open();
            }
            event.stopPropagation();
        }).on('mousedown', function (event) {
            event.preventDefault();
        })
    }
    /**
     * Move the datepicker up
     * on mobile devices
     */
    if ($(window).width() <= 768) {
        $('#time_root .picker__frame').css({
            bottom: '10%'
        });
    }

}());

$(function () {
    $('.nav').doubleTapToGo();
});

(function (window, document, undefined) {

    $('.alert-actions').exists(function(){
        if($(this).data('unsubscribeStatus')){
            messageAlert('You Have Unsubscribed From Email and Text Updates. <br><small>Click the resubscribe link below to receive email updates.</small>', 'primary');
        }
    });

})(window, document);

(function ($, window, document, undefined) {
    var body = $('body');
    var modal = $('#form-modal');
    var column = $('#scrolling-column');

    $('#more-filters-button').on('click', function (e) {

        if (modal.hasClass('transition-open')) {

            modalToggle($(this), 'More Filters <i class="fa fa-chevron-down"></i>');

        } else {

            $('.map-listing-results-summary').exists(function () {
                if (typeof e.isTrigger === "undefined") {
                    $('#scrolling-column').animate({
                        scrollTop: $('.map-listing-results-summary').outerHeight()
                    }, 250);
                    $('.bottom-row').css({bottom: '0'})
                } else {
                    $('.bottom-row').css({bottom: $('.map-listing-results-summary').outerHeight()})
                }
            });

            scrollTitle();
            modalToggle($(this), 'Hide Filters <i class="fa fa-chevron-up"></i>');

        }
    });

    var modalToggle = function (el, html) {
        $(el).html(html).toggleClass('modal-close');
        column.toggleClass('lock-scroll');
        modal.toggleClass('transition-open');
        body.toggleClass('lock-scroll');
        if ($('.transition-open').length) {
            var padding = $('#search-actions').height() + $('#header').outerHeight();
            $(modal).css({
                'padding-bottom': padding + 'px',
                height: window.innerHeight+'px'
            });
            $('#localize-widget').exists(function(){
                $(this).addClass('slide-down');
            });
        } else {
            $(modal).css({
                'padding-bottom': 0 + 'px',
                height: 0
            });
            $('#localize-widget').exists(function(){
                $(this).removeClass('slide-down');
            });
        }
    };

    var scrollTitle = function(){
        $('.content-title').exists(function () {
            $('html').animate({
                scrollTop: $(this).outerHeight()
            }, 250);
        });
    };

    //prevent Safari bottom tool bar from covering Apply Filter button
    window.onresize = function() {

        if (modal.hasClass('transition-open')) {
            $('.transition-open').css({
                height: window.innerHeight+'px'
            });
            scrollTitle();
        }
    };
    window.onresize(); //initial call to set

    $('.imagecheck').on('change', function (e) {
        $(document).trigger('imagecheck:state')
    });

    $(document).on('imagecheck:state', function (e) {
        $.each($('.imagecheck'), function (i, v) {
            if ($(v).is(':checked')) {
                $(v).parent('.imagecheck-group').addClass('checked');
            } else {
                $(v).parent('.imagecheck-group').removeClass('checked')
            }
        });
    });
})(jQuery, window, document);

(function ($, window, document, undefined) {

    $('.leaflet-control-zoom-in, .leaflet-control-zoom-out').attr('role', 'button').attr('tabindex', '0');

    var min = $('select[name="min"]') || {};
    var max = $('select[name="max"]') || {};
    var minBtn = ((min.data('selectpicker') || {}).$button || undefined);
    var maxBtn = ((max.data('selectpicker') || {}).$button || undefined);
    var minMenu = ((min.data('selectpicker') || {}).$menu || undefined);
    var maxMenu = ((max.data('selectpicker') || {}).$menu || undefined);

    if (typeof minBtn !== 'undefined') {
        minBtn.addClass('price-dropdown')
    }
    if (typeof maxBtn !== 'undefined') {
        maxBtn.addClass('price-dropdown');
    }
    if (typeof minMenu !== 'undefined') {
        minMenu.addClass('price-dropdown').selectpicker('refresh');
    }
    if (typeof maxMenu !== 'undefined') {
        maxMenu.addClass('price-dropdown').selectpicker('refresh');
    }

    $('select[name="min"], select[name="max"]').on('changed.bs.select', function (e) {
        var priceChange = new Event('price-change');
        window.dispatchEvent(priceChange);
    });

})(jQuery, window, document);

(function ($, window, document, undefined) {
    if ($('.star-rating')) {
        $('.star-rating').each(function (i, v) {
            var stars = $(v).children();
            var rating = parseInt($(v).data('rating')) || 0;

            for (i = 0; i < rating; i++) {

                $(stars[i]).addClass('checked')
            }
        });
    }
})(jQuery, window, document);

(function ($, window, document, undefined) {
    /**
     * Agent Roster: scroll results in to view
     * when using pagination
     */
    $('[data-paginated=1]').exists(function () {
        if (getUrlParam('page').length) {
            $('html, body').animate({
                scrollTop: $('[data-paginated=1]').offset().top - 80
            }, 300);
        }

    });
})(jQuery, window, document);

(function ($, window, document, undefined) {

    $(window).on("load resize scroll", function () {
        $(".lazy-img").each(function (i, n) {
            $(n).isInView() && $(n).css({"background-image": "url(" + $(n).data("src") + ")"})
        });
    });

})(jQuery, window, document);

(function ($, window, document, undefined) {

    $('.nav-item').on('click', '#pinterest-btn', function (e) {
        e.preventDefault();
        $('.pin-src').each(function (i, v) {
            if (!$(this).children().hasClass('pfind')) {
                $(this).prepend('<img class="pfind" src="' + $(v).data('pinterest-img') + '">')
            }

        });

        setTimeout(function () {
            selectPinImage('', '', document.getElementsByClassName('pin-src'))
        }, 500);

    });

})(jQuery, window, document);

$('#submit-form').on('click', function() {
    if($('input[name^="areas"]').val()) {
        $('#hidden_polygons').remove();
    }
});

(function() {
    const urlParams = new URLSearchParams(window.location.search);

    if (!urlParams.has('cro_debug')) {
        return;
    }

    const ppcValue = urlParams.get('ppc');

    if (ppcValue) {
        console.log('CRO DEBUGGING: PPC SET TO ' + ppcValue);
    } else {
        console.log('CRO DEBUGGING: PPC parameter does not exist.');
    }
})();

function formatPhone(val) {
    var num = val.value.replace(/\D/g, '');

    num = num.substring(0, 10);

    var isRequired = val.getAttribute('required');
    if (!isRequired && num.trim() === '') {
        return;
    }

    if (num.length >= 3 && num.length <= 6) {
        val.value = num.replace(/(\d{3})/, "$1-");
    } else if (num.length > 6) {
        val.value = num.replace(/(\d{3})(\d{3})/, "$1-$2-");
    } else {
        val.value = num;
    }

    var isValidPhoneNumber = /^[0-9]{3}-[0-9]{3}-[0-9]{4}$/.test(val.value);

    if (isValidPhoneNumber) {
        val.classList.remove('error');
    } else {
        val.classList.add('error');
    }
}

(function ($, window, document, undefined) {

    $.validate({
        form: 'form.validate',
        errorMessageClass: 'text-danger',
        scrollToTopOnError: true,
        onSuccess: function (form) {
            form.trigger('valid-form');
        }
    });

    /**
     * Location input depends on statuses when they're available.
     */
    $.validate({
        modules: 'logic',
        form: 'form.advanced-form',
        errorMessageClass: 'text-danger',
        scrollToTopOnError: false,
        onSuccess: function (form) {
            form.trigger('valid-form');
        },
        onError: function (form) {
            const $container = $('#form-modal');
            $container.animate({
                scrollTop: $(form).offset().top - $container.offset().top + $container.scrollTop()
            });
        }
    });

    /**
     * Custom pages lead form
     */
    $.validate({
        form : '#bee_lead_form',
        errorMessageClass: 'text-danger',
        onSuccess : function(form) {
            var $form = $(form);
            var formData = {};
            $form.find('input, select, textarea').each(function() {
                formData[this.name] = $(this).val();
            });
            if (!formData.phone || !String(formData.phone).trim()) {
                delete formData.phone_consent;
                delete formData.phone_consent_disclaimer;
            }
            $.ajax({
                url: '/ajax/api.php?add_lead=true',
                data: JSON.stringify(formData),
                contentType: 'application/json',
                method: "POST",
                success: function (response) {
                    // Lead was created
                    if (response && response.lead) {
                        $form[0].reset();
                        if (formData['backto']) {
                            window.location.href = formData['backto'];
                        }

                        messageAlert("Your request has been sent!");

                    // No lead received
                    } else {
                        messageAlert("There was an error, Please try again", 'danger');
                    }
                },
                error: function (response) {
                    messageAlert("There was an error, Please try again", 'danger');
                }
            });
            return false;
        }
    });

    $.formUtils.addValidator({
        name: 'status_validator',
        form: 'form.advanced-form',
        errorMessageClass: 'text-danger',
        scrollToTopOnError: false,
        validatorFunction : function(value, $el, config, language, $form) {
            if($('#areahide input[name=pak]').val()) {
                return true;
            } else {
                return false;
            }
        },
        errorMessageKey: 'noPakDetected',
        onSuccess: function (form) {
            form.trigger('valid-form');
        },
        onError: function (form) {
            const $container = $('#form-modal');
            $container.animate({
                scrollTop: $(form).offset().top - $container.offset().top + $container.scrollTop()
            });
        }
    })

})(jQuery, window, document);

/**
 * Custom Pages Search Bar styles.
 *
 * Ensures that the form inputs of the search bar
 * of Custom Pages contain the styles defined
 * in the advanced editor (Bee Editor)
 */
(function ($, window, document) {
    document.addEventListener("DOMContentLoaded", function() {
        var inputToken = $('.bee-field-location_search input.token-input.tt-input').get(0);
        var divTokenfield = $('.bee-field-location_search div.tokenfield.form-control').get(0);
        var buttons = $('.bee-form-row button.form-control');

        $('.bee-field-location_search').parent().closest('div.bee-form-row:first').css('align-items', 'flex-end');

        // Copy styles to location input
        if (inputToken && divTokenfield) {
            var inputStyles = window.getComputedStyle(inputToken);

            $(divTokenfield).css('background-color', inputStyles.backgroundColor);
            $(divTokenfield).css('color', inputStyles.color);
            $(inputToken).css('width', '100%');
        }

        // Copy styles to select inputs
        buttons.each(function() {
            var select = $(this).siblings('select').get(0);

            if (select) {
                var selectStyles = window.getComputedStyle(select);

                $(this).css('background-color', selectStyles.backgroundColor);
                $(this).css('color', selectStyles.color);
                $(this).css('border', selectStyles.border);
            }
        });
    });

    /**
     * Popular Options:
     * dynamically add dropdown options
     * when the select is clicked
     */
    (function ($, window, document, undefined) {
        $('.popular-options-select').on('click', function (ev) {
            const select = $(this).find('select');
            const optionName = select.data('option_name');
            $('.bs-searchbox').children('.form-control').attr('placeholder', 'Type to search');

            if (select.children('option').length <= 1) {
                const optionsArray = JSON.parse(sessionStorage.getItem(`options-${optionName}`)) || getItemsToSelect(select, optionName);
                if (optionsArray?.length) {
                    addOptionsToSelect(select, optionsArray);
                }
            }
        });

        const getItemsToSelect = (select, optionName) => {
            $.ajax({
                type: "GET",
                url: ajaxPath,
                data: {popular_option: optionName},
                beforeSend() {
                    select.selectpicker('setStyle', 'typeahead-spinner');
                },
                success(response) {
                    if (response.length > 0) {
                        sessionStorage.setItem(`options-${optionName}`, JSON.stringify(response));
                        addOptionsToSelect(select, response);
                    }
                    select.selectpicker('setStyle', 'typeahead-spinner', 'remove');
                },
                error(xhr, status, error) {
                    // console.error('Ajax request failed');
                    // console.error('Status:', status);
                    // console.error('Error:', error);
                    select.selectpicker('setStyle', 'typeahead-spinner', 'remove');
                }
            });
        };

        const addOptionsToSelect = (select, optionsArray) => {
            optionsArray.forEach(option => {
                select.append($('<option>', {
                    value: option.value,
                    text: option.text
                }));
            });

            select.selectpicker('refresh');
        };

    })(jQuery, window, document);

    /**
     * Rental Beast integration
     * Check listing status and update CTA button text
     */
    (function() {
        const $rentalBeastCta = $('.rental-app-cta');
        const $rentalBeastBtn = $('#rentalBeastDataBtn');
        const $rentalBeastBtnText = $('.rental-beast-btn-text');
        const $rentalBeastModalBtnText = $('#rentalBeastSubmitBtnText');

        if ($rentalBeastCta.length === 0) {
            return;
        }

        const mls = $rentalBeastBtn.data('mls');
        const mlsid = $rentalBeastBtn.data('mlsid');
        const listingAgentEmail = $rentalBeastBtn.data('listing-agent-email');
        const listingAgentName = $rentalBeastBtn.data('listing-agent-name');
        const listingAgentPhone = $rentalBeastBtn.data('listing-agent-phone');
        const buyerAgentEmail = $rentalBeastBtn.data('buyer-agent-email');
        const buyerAgentName = $rentalBeastBtn.data('buyer-agent-name');
        const buyerAgentPhone = $rentalBeastBtn.data('buyer-agent-phone');
        const listingAddress = $rentalBeastBtn.data('listing-address');
        const listingCity = $rentalBeastBtn.data('listing-city');
        const listingState = $rentalBeastBtn.data('listing-state');
        const listingPostalcode = $rentalBeastBtn.data('listing-postalcode');
        const listingCountry = $rentalBeastBtn.data('listing-country');
        const listingRent = $rentalBeastBtn.data('listing-rent');
        const domain = window.location.hostname;
        // CTA from initial status (apply_now | request_to_apply); sent on submit so server doesn't re-check status
        let currentRentalBeastCta = 'request_to_apply';

        if (!mls || !mlsid || !listingAgentEmail) {
            $rentalBeastCta.hide();
            return;
        }

        $.ajax({
            url: ajaxPath,
            method: 'GET',
            data: {
                action: 'rental_beast_status',
                mls_id: mls,
                mls_listing_id: mlsid,
                listing_agent_email: listingAgentEmail,
                domain: domain
            },
            dataType: 'json',
            success: function(response) {
                if (response && response.success === true && response.data) {
                    const data = response.data;

                    // Hide CTA when the API does not return a displayable action
                    if (data.cta !== 'apply_now' && data.cta !== 'request_to_apply') {
                        $rentalBeastCta.hide();
                        return;
                    }

                    // Show CTA and update button text based on CTA type
                    $rentalBeastCta.show();
                    currentRentalBeastCta = (data.cta === 'apply_now') ? 'apply_now' : 'request_to_apply';

                    if (data.cta === 'apply_now') {
                        $rentalBeastBtnText.text('Apply Now');
                        if ($rentalBeastModalBtnText.length) {
                            $rentalBeastModalBtnText.text('Apply Now');
                        }
                    } else {
                        $rentalBeastBtnText.text('Request Application');
                        if ($rentalBeastModalBtnText.length) {
                            $rentalBeastModalBtnText.text('Request to Apply');
                        }
                    }
                } else {
                    // Hide on error or if not enabled
                    $rentalBeastCta.hide();
                }
            },
            error: function() {
                // Hide on error
                $rentalBeastCta.hide();
            }
        });

        // GA: Rental Beast CTA click (request to apply vs apply now)
        $('.rental-beast-cta-btn').on('click', function() {
            if (currentRentalBeastCta === 'apply_now') {
                window.IRESendEvent?.('rental_app_CTA_applynow');
            } else {
                window.IRESendEvent?.('rental_app_CTA_request');
            }
        });

        // Rental Beast form submission handler
        $('#rentalBeastForm').on('submit', function(e) {
            e.preventDefault();

            const $form = $(this);
            const $submitBtn = $('#rentalBeastSubmitBtn');
            const originalBtnText = $submitBtn.html();
            const phone = $('#rentalBeastPhone').val();
            let isPhoneValid = false;

            let formattedPhone = phone.replace(/[^\d-]/g, '');
            if (!formattedPhone.includes('-')) {
                if (formattedPhone.length === 10) {
                    formattedPhone = formattedPhone.replace(/(\d{3})(\d{3})(\d{4})/, '$1-$2-$3');
                }
            }

            $.ajax({
                url: '/ajax/api.php?validate_phone=1',
                method: 'POST',
                data: JSON.stringify({ phone: formattedPhone, country: 'US' }),
                contentType: 'application/json',
                dataType: 'json',
                async: false,
                success: function(phoneValidation) {
                    isPhoneValid = phoneValidation && phoneValidation.valid === true;
                },
                error: function() {
                    isPhoneValid = false;
                }
            });

            if (!isPhoneValid) {
                messageAlert('Enter a valid phone number', 'danger');
                return;
            }

            const formData = {
                action: 'rental_beast_submit',
                mls: mls,
                mlsid: mlsid,
                listing_agent_email: listingAgentEmail,
                listing_agent_name: listingAgentName,
                listing_agent_phone: listingAgentPhone,
                buyer_agent_email: buyerAgentEmail,
                buyer_agent_name: buyerAgentName,
                buyer_agent_phone: buyerAgentPhone,
                listing_address: listingAddress,
                listing_city: listingCity,
                listing_state: listingState,
                listing_postalcode: listingPostalcode,
                listing_country: listingCountry,
                listing_rent: listingRent,
                cta: currentRentalBeastCta,
                fullName: $('#rentalBeastFullName').val(),
                phone: $('#rentalBeastPhone').val(),
                email: $('#rentalBeastEmail').val(),
                domain: domain
            };

            $submitBtn.html('Submitting <i class="fa fa-refresh fa-spin"></i>').prop('disabled', true);

            $.ajax({
                url: ajaxPath,
                method: 'POST',
                data: formData,
                dataType: 'json',
                success: function(response) {
                    if (response && response.success === true) {
                        if (currentRentalBeastCta === 'apply_now') {
                            window.IRESendEvent?.('rental_app_form_applynow_submitted');
                        } else {
                            window.IRESendEvent?.('rental_app_form_request_submitted');
                        }
                        // Apply Now: redirect when API returns a valid redirect URL
                        if (response.redirect_url && response.redirect_url !== '#' && response.redirect_url !== '') {
                            window.location.href = response.redirect_url;
                            return;
                        }
                        // Request to Apply: show confirmation modal (no redirect)
                        $('#rentalBeastModal').modal('hide');
                        $form[0].reset();
                        $submitBtn.html(originalBtnText).prop('disabled', false);

                        var agentName = $rentalBeastBtn.data('listing-agent-name') || 'Agent Name';
                        var agentPhone = $rentalBeastBtn.data('listing-agent-phone') || 'Agent Phone';
                        $('#rentalBeastRequestSentDomain').text(domain);
                        $('#rentalBeastRequestSentAgentName').text(agentName);
                        $('#rentalBeastRequestSentAgentPhone').text(agentPhone);
                        $('#rentalBeastRequestSentModal').modal('show');
                    } else {
                        messageAlert(response.error || 'There was an error. Please try again.', 'danger');
                        $submitBtn.html(originalBtnText).prop('disabled', false);
                    }
                },
                error: function() {
                    messageAlert('There was an error. Please try again.', 'danger');
                    $submitBtn.html(originalBtnText).prop('disabled', false);
                }
            });
        });
    })();
})(jQuery, window, document);
